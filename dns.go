package main

import (
	"context"
	"coredns/pb"
	"fmt"
	"log/slog"
	"net/netip"

	"codeberg.org/miekg/dns"
	"codeberg.org/miekg/dns/dnsutil"
	"codeberg.org/miekg/dns/rdata"
)

type dnsServer struct {
	pb.UnimplementedDnsServiceServer
}

func (d *dnsServer) Query(ctx context.Context, in *pb.DnsPacket) (*pb.DnsPacket, error) {
	slog.Info("Received query hello watch")

	inMessage := &dns.Msg{}
	inMessage.Data = in.Msg
	if err := inMessage.Unpack(); err != nil {
		slog.Error("Failed to unpack message", slog.String("error", err.Error()))
		return nil, fmt.Errorf("failed to unpack message: %w", err)
	}

	r := inMessage.Copy()

	r.Authoritative = true
	dnsutil.SetReply(r, inMessage)

	for _, q := range inMessage.Question {
		header := dns.Header{Name: q.Header().Name, Class: dns.ClassINET, TTL: 10}

		slog.Info("Received query", "name", q.Header().Name, "class", dnsutil.ClassToString(q.Header().Class), "type", dnsutil.TypeToString(dns.RRToType(q)))

		switch dns.RRToType(q) {
		case dns.TypeA:
			r.Answer = append(r.Answer, &dns.A{Hdr: header, A: rdata.A{Addr: netip.AddrFrom4([4]byte{127, 0, 0, 2})}})
		case dns.TypeAAAA:
			r.Answer = append(r.Answer, &dns.AAAA{Hdr: header, AAAA: rdata.AAAA{Addr: netip.AddrFrom4([4]byte{127, 0, 0, 2})}})
		case dns.TypeCNAME:
			slog.Info("Answering CNAME")
			r.Answer = append(r.Answer, &dns.CNAME{Hdr: header, CNAME: rdata.CNAME{Target: "test.com."}})
		}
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
