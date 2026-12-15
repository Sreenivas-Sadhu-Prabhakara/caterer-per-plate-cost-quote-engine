// Command caterer-per-plate-cost-quote-engine costs a catering menu from the
// ingredients up.
//
// A caterer quotes per plate. The plate cost behind that quote is usually a
// remembered figure, and the remembered figure is nearly always low, because
// the three things that move it — market prices, kitchen yields and the
// conversion between the sack you buy and the gram you cook — all move
// against you quietly.
//
// So this tool does the arithmetic and refuses to invent the inputs. You
// enter the ingredients with the pack you buy them in and what you last paid,
// and the losses between that pack and the plate. It derives what has to be
// bought, what a plate costs, what it should be quoted at, and shows every
// step of how it got there. An ingredient with no price against it reports
// "no price entered" and leaves the dish incomplete; it never costs nothing.
//
// It is one binary with no dependencies outside the Go standard library. It
// serves a small web interface on the loopback address and stores everything
// in one plain JSON file on the same machine. It makes no outbound network
// connection of any kind: no telemetry, no update check, no price feed.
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
	data := flag.String("data", "./caterer-per-plate-cost-quote-engine-data.json", "path to the local data file: your prices, your yields, your recipes")
	flag.Parse()

	if err := run(*addr, *data); err != nil {
		log.Fatalf("caterer-per-plate-cost-quote-engine: %v", err)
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
		Handler:           NewServer(store, ui),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	out := log.New(os.Stdout, "", 0)
	out.Printf("Caterer per-plate cost & quote engine")
	out.Printf("  open      http://%s", listener.Addr().String())
	out.Printf("  data file %s", store.Path())
	out.Printf("  offline   nothing is sent anywhere; stop with Ctrl-C")

	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
