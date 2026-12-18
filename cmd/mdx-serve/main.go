// Command mdx-serve serves this checkout so the browser reader can open
// /web/ without a Python or Node static server.
package main

import (
	"fmt"
	"net/http"
	"os"
)

func main() {
	port := "8765"
	if len(os.Args) > 1 {
		port = os.Args[1]
	}
	address := "127.0.0.1:" + port
	fmt.Printf("serving http://%s/web/ (Ctrl+C stops)\n", address)
	if err := http.ListenAndServe(address, http.FileServer(http.Dir("."))); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
