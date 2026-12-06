package main

import (
	"context"
	"encoding/json"
	"log"
	"net"
	"strings"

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
	aclInterceptor := func(ctx context.Context,
		req interface{},
		info *grpc.UnaryServerInfo,
		handler grpc.UnaryHandler,
	) (interface{}, error) { // перенесли чтобы у нас был доступ к данным aclData
		md, _ := metadata.FromIncomingContext(ctx)
		mdRequest := md.Get("consumer")
		if mdRequest == nil {
			return nil, status.Error(codes.Unauthenticated, "missing consumer")
		}
		if len(mdRequest) != 0 {
			allowedMethods, ok := aclData[mdRequest[0]]
			if !ok {
				return nil, status.Error(codes.Unauthenticated, "missing consumer")
			}
			for _, method := range allowedMethods {
				if method == info.FullMethod {
					return handler(ctx, req)
				}
				if strings.HasSuffix(method, "/*") { // пройтись дебаггом повторно
					methodPrefix := strings.TrimSuffix(method, "*")
					if strings.HasPrefix(info.FullMethod, methodPrefix) {
						return handler(ctx, req)
					}
				}
			}
			return nil, status.Error(codes.Unauthenticated, "missing consumer")
		}
		return handler(ctx, req)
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
