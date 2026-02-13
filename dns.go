package main

import (
	"context"
	"coredns/pb"
	"coredns/pkg/config"
	"fmt"
	"log/slog"

	"codeberg.org/miekg/dns"
	"codeberg.org/miekg/dns/dnsutil"
)

type dnsServer struct {
	pb.UnimplementedDnsServiceServer
}

func (d *dnsServer) Query(ctx context.Context, in *pb.DnsPacket) (*pb.DnsPacket, error) {
	inMessage := &dns.Msg{}
	inMessage.Data = in.Msg
	if err := inMessage.Unpack(); err != nil {
		slog.Error("Failed to unpack message", slog.String("error", err.Error()))
		return nil, fmt.Errorf("failed to unpack message: %w", err)
	}

	r := inMessage.Copy()

	r.Authoritative = true
	r = dnsutil.SetReply(r, inMessage)

	for _, q := range inMessage.Question {
		slog.Info("Received query", "name", q.Header().Name, "class", dnsutil.ClassToString(q.Header().Class), "type", dnsutil.TypeToString(dns.RRToType(q)))

		record, err := config.Get(q.Header().Name)
		if err != nil {
			slog.Error("Failed to get record", slog.String("error", err.Error()))
			return nil, fmt.Errorf("failed to get record: %w", err)
		}

		if len(record) == 0 {
			slog.Error("No record found", slog.String("name", q.Header().Name))
			continue
		}

		recordType := dnsutil.TypeToString(dns.RRToType(record[0]))

		slog.Info("Answering", slog.Any("answer-type", recordType))
		r.Answer = append(r.Answer, record...)
	}

	if len(r.Answer) == 0 {
		r.Rcode = dns.RcodeNameError
	}

	slog.Info("Answering", slog.Any("answer", r.Answer))

	if err := r.Pack(); err != nil {
		slog.Error("Failed to pack message", slog.String("error", err.Error()))
		return nil, fmt.Errorf("failed to pack message: %w", err)
	}

	return &pb.DnsPacket{Msg: r.Data}, nil
}
