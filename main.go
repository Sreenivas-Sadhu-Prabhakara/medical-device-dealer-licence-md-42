// Command medical-device-dealer-licence-md-42 keeps the records a medical
// device dealer registered on Form MD-42 is asked for under the Medical Devices
// Rules 2017: the registration certificate and its five-yearly retention fee,
// a device master tagged by risk class, append-only purchase and sale
// registers with batch, expiry and maker details, and a recall and complaint
// log that traces which customers received an affected batch.
//
// One binary, Go standard library only. It serves a local web page on the
// loopback address and keeps everything in one JSON file on this machine. It
// makes no outbound network connection of any kind.
package main

import (
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"time"
)

//go:embed web
var webFiles embed.FS

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "address to listen on; loopback only unless you deliberately change it")
	data := flag.String("data", "./medical-device-dealer-licence-md-42-data.json", "path to the local data file")
	flag.Parse()
	if err := run(*addr, *data); err != nil {
		log.Fatalf("medical-device-dealer-licence-md-42: %v", err)
	}
}

func run(addr, data string) error {
	store, err := OpenStore(data)
	if err != nil {
		return err
	}
	ui, err := fs.Sub(webFiles, "web")
	if err != nil {
		return fmt.Errorf("could not open the embedded interface: %w", err)
	}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("could not listen on %s: %w", addr, err)
	}
	server := &http.Server{
		Handler:           NewServer(store, ui, time.Now),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	out := log.New(os.Stdout, "", 0)
	out.Printf("Medical device dealer: MD-42 registration and sale records")
	out.Printf("  open      http://%s", listener.Addr().String())
	out.Printf("  data file %s", store.Path())
	out.Printf("  offline   nothing is sent anywhere; stop with Ctrl-C")
	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
