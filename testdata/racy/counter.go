// Package racy deliberately has an unsynchronized counter for detector tests.
package racy

type Counter struct{ n int }

func (c *Counter) Add() { c.n++ }
