cat << 'EOF' > server.go
package main

import "fmt"

func main() {
    // Start the server
    fmt.Println("Server is starting on port 8080...")

    // TODO: add authentication
    if user == nil {
        fmt.Println("Forbidden!")
        return
    }
}
EOF
