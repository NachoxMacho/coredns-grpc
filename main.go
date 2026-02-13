package main

import (
	"context"
	"coredns/pb"
	"coredns/pkg/config"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"syscall"
	"time"

	"codeberg.org/miekg/dns"
	"codeberg.org/miekg/dns/rdata"
	"github.com/grafana/pyroscope-go"
	"google.golang.org/grpc"
)

func gracefulShutdown(apiServer *http.Server, done chan bool) {
	// Create context that listens for the interrupt signal from the OS.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// Listen for the interrupt signal.
	<-ctx.Done()

	slog.Info("shutting down gracefully, press Ctrl+C again to force")

	// The context is used to inform the server it has 5 seconds to finish
	// the request it is currently handling
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := apiServer.Shutdown(ctx); err != nil {
		slog.Error("server shutdown failed", slog.String("error", err.Error()))
	}

	slog.Warn("server exiting")

	// Notify the main goroutine that the shutdown is complete
	done <- true
}

func main() {
	err := run()
	if err != nil {
		slog.Error("failed to run", slog.String("error", err.Error()))
	}
}

func run() error {
	pyroscopeAddr := os.Getenv("PYROSCOPE_ADDR")
	if pyroscopeAddr != "" {
		pyro, err := pyroscope.Start(pyroscope.Config{
			ApplicationName: "vpa-prometheus-exporter",
			ServerAddress:   pyroscopeAddr,
			ProfileTypes: []pyroscope.ProfileType{
				pyroscope.ProfileCPU,
				pyroscope.ProfileInuseObjects,
				pyroscope.ProfileAllocObjects,
				pyroscope.ProfileInuseSpace,
				pyroscope.ProfileAllocSpace,
				pyroscope.ProfileGoroutines,
				pyroscope.ProfileMutexCount,
				pyroscope.ProfileMutexDuration,
				pyroscope.ProfileBlockCount,
				pyroscope.ProfileBlockDuration,
			},
		})
		if err != nil {
			slog.Warn("failed to connect to profiler", slog.String("error", err.Error()))
		}
		defer func() {
			err := pyro.Stop()
			if err != nil {
				slog.Error("stopped profiling", slog.String("error", err.Error()))
			}
		}()
	}

	traceAddr := os.Getenv("OTEL_ENDPOINT")
	if traceAddr != "" {
		ctx, shutdown, err := InitializeTracer(traceAddr)
		if err != nil {
			slog.Error("Failed to initialize tracer", slog.String("Error", err.Error()))
			return err
		}
		defer func() {
			err := shutdown(ctx)
			if err != nil {
				slog.Error("Failed to shutdown tracer", slog.String("Error", err.Error()))
			}
		}()
	}

	Setup()

	server := NewServer()

	grpcServer := grpc.NewServer()
	pb.RegisterDnsServiceServer(grpcServer, &dnsServer{})

	go func() {
		lis, err := net.Listen("tcp", ":8082")
		if err != nil {
			panic(err)
		}
		slog.Info("gRPC server listening", slog.String("url", lis.Addr().String()))
		panic(grpcServer.Serve(lis))
	}()

	// Create a done channel to signal when the shutdown is complete
	done := make(chan bool, 1)

	// Run graceful shutdown in a separate goroutine
	go gracefulShutdown(server, done)

	slog.Info("Server starting", slog.String("url", server.Addr))

	err := server.ListenAndServe()
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("http server error: %s", err)
	}

	// Wait for the graceful shutdown to complete
	<-done
	return nil
}

func Setup() error {

	k8sApiServerIP := os.Getenv("KUBERNETES_API_SERVER_IP_ADDRESS")
	k8sApiServerDNSName := os.Getenv("KUBERNETES_API_SERVER_DNS_NAME")
	parsedIP, err := netip.ParseAddr(k8sApiServerIP)
	if err != nil {
		return fmt.Errorf("failed to parse IP address: %w", err)
	}

	k8sDNSRecord := dns.A{
		Hdr: dns.Header{
			Name:  k8sApiServerDNSName,
			Class: dns.ClassINET,
			TTL:   30,
		},
		A: rdata.A{
			Addr: parsedIP,
		},
	}

	slog.Info("Adding record", slog.String("name", k8sApiServerDNSName), slog.String("ip", parsedIP.String()))
	config.Put(&k8sDNSRecord)
	duplicate := k8sDNSRecord.Clone().(*dns.A)
	duplicate.A.Addr = netip.AddrFrom4([4]byte{127, 0, 0, 1})
	config.Put(duplicate)

	return nil
}
