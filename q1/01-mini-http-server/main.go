package main

import(
	"fmt"
	"log"
	"net"
	"strings"
	"time"
)

func main() {

	ln, err := net.Listen("tcp", ":8080")

	if err != nil{
		log.Fatal("Error: ", err)
	}

	fmt.Println("Listening on :8080")

	defer ln.Close()


	for {
		conn, err := ln.Accept()
		if err != nil {
			log.Println("Error: ", err)
			continue
		}
		go handleConn(conn)
	}
}



func handleConn(conn net.Conn){

	fmt.Println("Client connected: ", conn.RemoteAddr())

	defer conn.Close()

	buf := make([]byte, 4096)

	n, err := conn.Read(buf)

	fmt.Println("Message received")

	if err != nil {
		log.Println("Error: ", err)
		return
	}

	fmt.Printf("--- received %d bytes ---\n%s\n", n, buf[:n])

	req := string(buf[:n])

	fmt.Println(strings.Fields(req))

	lines := strings.Split(req, "\r\n")

	fmt.Println(lines)

	parts := strings.Fields(lines[0])

	if len(parts) < 2{
		fmt.Println("Invalid request")
		return
	}
	method := parts[0]
	path := parts[1]
	
	fmt.Println(method, path)

	var statusLine, body string

	switch path {
		case "/hello":
			statusLine = "HTTP/1.1 200 OK"
			body = "Hello!\n"
		case "/health":
			statusLine = "HTTP/1.1 200 OK"
			body = "ok\n"
		case "/slow":
			time.Sleep(3 * time.Second)
			statusLine = "HTTP/1.1 200 OK"
			body = "Slow done!\n"
		default:
			statusLine = "HTTP/1.1 404 Not Found"
			body = "Not Found\n"
	}

	res := fmt.Sprintf(
		"%s\r\nContent-Type: text/plain\r\nContent-Length: %d\r\n\r\n%s",
		statusLine, len(body), body,
	)

	_, err = conn.Write([]byte(res))

	if err != nil {
		log.Println("Write error:", err)
		return
	}

	
}