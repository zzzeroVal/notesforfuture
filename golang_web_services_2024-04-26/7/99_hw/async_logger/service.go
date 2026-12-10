package main

import (
	"context"
	"encoding/json"
	"log"
	"net"
	"strings"
	"sync"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type bizServer struct {
	UnimplementedBizServer
}
type adminServer struct {
	UnimplementedAdminServer
	subscribers *logSubscribers
}
type logSubscribers struct {
	channels []chan *Event
	mu       *sync.Mutex
}

func (b bizServer) Check(ctx context.Context, nothing *Nothing) (*Nothing, error) {
	return &Nothing{}, nil
}
func (b bizServer) Test(ctx context.Context, in *Nothing) (*Nothing, error) {
	return &Nothing{}, nil
}
func (b bizServer) Add(ctx context.Context, nothing *Nothing) (*Nothing, error) {
	return &Nothing{}, nil
}

func (adm adminServer) Logging(_ *Nothing, stream Admin_LoggingServer) error {
	channel := make(chan *Event)
	for {
		select {
		case <-stream.Context().Done():
			return nil
		case event := <-channel: // #2 забыл что мы можем сразу в case вычитать из канала и сохранить
			if err := stream.Send(event); err != nil {
				log.Printf("error: %v", err)
				return err
			}
		}
	}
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
	checkACL := func(ctx context.Context, fullMethod string) error { // из fullMethod мы получаем имя метода(подсказал гпт, так как я сначала передал req interface{}
		md, _ := metadata.FromIncomingContext(ctx)
		mdRequest := md.Get("consumer")
		if len(mdRequest) == 0 {
			return status.Error(codes.Unauthenticated, "missing consumer")
		}
		allowedMethods, ok := aclData[mdRequest[0]]
		if !ok {
			return status.Error(codes.Unauthenticated, "missing consumer")
		}
		for _, method := range allowedMethods {
			if method == fullMethod {
				return nil
			}
			if strings.HasSuffix(method, "/*") {
				methodPrefix := strings.TrimSuffix(method, "*")
				if strings.HasPrefix(fullMethod, methodPrefix) {
					return nil
				}
			}
		}
		return status.Error(codes.Unauthenticated, "missing consumer")
	}

	chanForEvents := &logSubscribers{make([]chan *Event, 0), &sync.Mutex{}}

	aclInterceptor := func(ctx context.Context,
		req interface{},
		info *grpc.UnaryServerInfo,
		handler grpc.UnaryHandler,
	) (interface{}, error) { // перенесли чтобы у нас был доступ к данным aclData
		err := checkACL(ctx, info.FullMethod)
		if err != nil {
			return nil, err
		}
		event := &Event{Method: info.FullMethod}
		for _, channel := range chanForEvents.channels {
			select {
			case channel <- event:
			default:
			}
		}
		return handler(ctx, req)
	}
	aclStreamInterceptor := func(srv interface{},
		ss grpc.ServerStream,
		info *grpc.StreamServerInfo,
		handler grpc.StreamHandler,
	) error {
		err := checkACL(ss.Context(), info.FullMethod)
		if err != nil {
			return err
		}
		return handler(srv, ss)
	}

	aclUnaryOption := grpc.UnaryInterceptor(aclInterceptor) // через что мы подключаемся к серверу
	aclStreamOption := grpc.StreamInterceptor(aclStreamInterceptor)
	server := grpc.NewServer(aclUnaryOption, aclStreamOption)
	RegisterBizServer(server, bizServer{UnimplementedBizServer{}})
	RegisterAdminServer(server, adminServer{UnimplementedAdminServer{}, chanForEvents})
	go server.Serve(listener)
	go func() {
		<-ctx.Done()
		server.Stop()
	}()
	return err
}
