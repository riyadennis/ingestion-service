package server

import (
	"context"
	"errors"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/riyadennis/ingestion-service/business"
	"github.com/sirupsen/logrus"

	"github.com/riyadennis/ingestion-service/app/rest"
)

// timeOut 30 seconds to support large file uploads upto 100MP
const timeOut = 30 * time.Second

var (
	errEmptyPort           = errors.New("port number empty")
	errPortNotAValidNumber = errors.New("port number is not a valid number")
	errPortReserved        = errors.New("port is a reserved number")
	errPortBeyondRange     = errors.New("port is beyond the allowed range")
)

// Server have all the setup needed to run and shut down a http server
type Server struct {
	restServer  http.Server
	ServerError chan error
	ShutDown    chan os.Signal
}

// NewServer creates a server instance with error and shutdown channels initialized
func NewServer(restPort string) (*Server, error) {
	errChan := make(chan error, 2)
	shutdown := make(chan os.Signal, 1)

	err := validatePort(restPort)
	if err != nil {
		return nil, err
	}
	return &Server{
		restServer: http.Server{
			Addr: ":" + restPort,
			// prevent slow clients from holding connections indefinitely
			ReadTimeout:  timeOut,
			WriteTimeout: timeOut,
			// prevent Slowloris attack
			ReadHeaderTimeout: 10 * time.Second,
			// close idle keep-alive connections
			IdleTimeout: 120 * time.Second,
			// IMB max header size to prevent memory attacks
			MaxHeaderBytes: 1 << 20,
		},
		ServerError: errChan,
		ShutDown:    shutdown,
	}, nil
}

// Run registers routes and starts a webserver
// and waits to receive from shutdown and error channels
func (s *Server) Run(logger *logrus.Logger, bu *business.BucketUpload, auth *business.Authenticator,
	indexer *business.Indexer, searcher *business.Searcher) error {
	s.restServer.Handler = rest.LoadRESTEndpoints(logger, bu, auth, indexer, searcher)
	// Start the service
	go func() {
		logger.Printf("server running on port %s", s.restServer.Addr)
		s.ServerError <- s.restServer.ListenAndServe()
	}()

	select {
	case err := <-s.ServerError:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case sig := <-s.ShutDown:
		logger.Printf("main: %v: Start shutdown", sig)
		// Give outstanding requests a deadline for completion.
		ctx, cancel := context.WithTimeout(context.Background(), timeOut)
		defer cancel()

		err := s.restServer.Shutdown(ctx)
		if err != nil {
			return err
		}
	}

	return nil
}

func validatePort(port string) error {
	if port == "" {
		return errEmptyPort
	}

	addr, err := strconv.ParseInt(port, 10, 64)
	if err != nil {
		return errPortNotAValidNumber
	}

	if addr < 1024 {
		return errPortReserved
	}

	if addr > 65535 {
		return errPortBeyondRange
	}

	return nil
}
