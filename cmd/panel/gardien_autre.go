//go:build !linux

package main

import (
	"errors"
	"io"
)

func runGardien([]string, io.Reader, io.Writer) error {
	return errors.New("le gardien ne tourne que sur le serveur Linux")
}
