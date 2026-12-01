package main

import (
	"context"
	"encoding/json"
	"log"
	"net"

	"google.golang.org/grpc"
)

func StartMyMicroservice(ctx context.Context, listenAddr string, ACLData string) (err error) {
	aclData := make(map[string][]string)
	err = json.Unmarshal([]byte(ACLData), &aclData) // тупанул на конвертации ACLData (хотел сделать иначе)
	if err != nil {
		log.Printf("error: %v", err)
		return err
	}
	listener, err := net.Listen("tcp", listenAddr)
	if err != nil {
		log.Printf("error: %v", err)
		return err
	}
	server := grpc.NewServer()
	go server.Serve(listener)
	go func() {
		<-ctx.Done()
		server.Stop()
	}()
	return err
}
