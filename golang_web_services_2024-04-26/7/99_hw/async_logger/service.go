package main

import (
	"context"
	"encoding/json"
	"log"
	"net"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type bizServer struct {
	UnimplementedBizServer
}

func (b bizServer) Check(ctx context.Context, nothing *Nothing) (*Nothing, error) {
	return &Nothing{}, nil
}
func aclInterceptor(ctx context.Context,
	req interface{},
	info *grpc.UnaryServerInfo,
	handler grpc.UnaryHandler,
) (interface{}, error) {
	md, _ := metadata.FromIncomingContext(ctx)
	if md.Get("consumer") == nil {
		return nil, status.Error(codes.Unauthenticated, "missing consumer")
	}
	return handler(ctx, req)
}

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
	aclOption := grpc.UnaryInterceptor(aclInterceptor) // через что мы подключаемся к серверу
	server := grpc.NewServer(aclOption)
	RegisterBizServer(server, bizServer{UnimplementedBizServer{}})
	go server.Serve(listener)
	go func() {
		<-ctx.Done()
		server.Stop()
	}()
	return err
}
