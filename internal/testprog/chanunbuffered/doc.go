// File doc.go holds the package comment of the chan-unbuffered sample.

// Package chanunbuffered is the sample of the conc.channel_block case of a send: four fast producers send on one unbuffered channel to a
// consumer that is slower than they are, so each send waits. Its corrected version buffers the channel, makes the consumer faster and
// paces the producers (RFC-0006 §9 T6; PRJ-08 §3). It is internal to the module (ADR-0017).
package chanunbuffered
