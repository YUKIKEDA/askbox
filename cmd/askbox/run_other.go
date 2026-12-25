//go:build !windows

package main

import "context"

func run(start func(context.Context) error) error { return console(start) }
