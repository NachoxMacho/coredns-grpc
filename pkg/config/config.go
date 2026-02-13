package config

import (
	"errors"
	"log/slog"
	"slices"

	"codeberg.org/miekg/dns"
	"codeberg.org/miekg/dns/dnsutil"
)

var dnsRecords = make(map[string]dns.RRset)

var ErrorNotFound = errors.New("no record found")

func Put(rr dns.RR) error {
	existing, ok := dnsRecords[hash(rr.Header().Name)]

	// If DNS record doesn't exist then we add it to the list to track
	if !ok {
		slog.Info("Adding record", slog.String("name", rr.Header().Name))
		dnsRecords[hash(rr.Header().Name)] = []dns.RR{rr}
		return nil
	}

	// Already in the field
	if slices.Contains(existing, rr) {
		slog.Info("Record already exists", slog.String("name", rr.Header().Name))
		return nil
	}

	// If it already exists, but not in there see if we can add to existing
	newSet := append(existing, rr)
	if dnsutil.IsRRset(newSet) {
		slog.Info("Adding record", slog.String("name", rr.Header().Name))
		dnsRecords[hash(rr.Header().Name)] = newSet
		return nil
	}

	// If not we overwrite the existing record
	slog.Info("Overwriting record", slog.String("name", rr.Header().Name))
	dnsRecords[hash(rr.Header().Name)] = []dns.RR{rr}
	return nil
}

func Get(name string) (dns.RRset, error) {
	val, ok := dnsRecords[hash(name)]
	if !ok {
		return nil, ErrorNotFound
	}
	return val, nil
}

func hash(name string) string {
	return name
}

func Delete(name string) error {
	delete(dnsRecords, hash(name))
	return nil
}
