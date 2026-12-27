package desktop

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"

	"modelai.website/maiimg/internal/imaging"
)

const ContentSecurityPolicy = "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"
const websiteURL = "https://www.modelai.website/"
const featureRequestURL = "https://github.com/" + releaseRepository + "/issues/new?template=feature_request.yml"

type Host interface {
	OpenImage() (string, error)
	SaveImage(name, format string) (string, error)
	OpenURL(url string) error
}

type ImageInfo struct {
	imaging.Info
	Name string `json:"name"`
}

type Service struct {
	host    Host
	version string
	edit    sync.Mutex
	mu      sync.RWMutex
	doc     *imaging.Document
	path    string
	cancel  context.CancelFunc
	preview atomic.Bool
}

func NewService(host Host, version string) *Service {
	return &Service{host: host, version: version}
}

func (s *Service) OpenWebsite() error {
	return s.host.OpenURL(websiteURL)
}

func (s *Service) OpenFeatureRequest() error {
	return s.host.OpenURL(featureRequestURL)
}

func (s *Service) Open() (*ImageInfo, error) {
	if !s.edit.TryLock() {
		return nil, errors.New("Finish the current operation before opening another image.")
	}
	defer s.edit.Unlock()

	path, err := s.host.OpenImage()
	if err != nil || path == "" {
		return nil, err
	}
	doc, err := imaging.Open(path)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.doc, s.path = doc, path
	s.mu.Unlock()
	return &ImageInfo{Info: doc.Info(), Name: filepath.Base(path)}, nil
}

func (s *Service) Preview(ctx context.Context, frame int) (string, error) {
	s.mu.RLock()
	doc := s.doc
	s.mu.RUnlock()
	if doc == nil {
		return "", errors.New("Open an image first.")
	}
	if !s.preview.CompareAndSwap(false, true) {
		return "", errors.New("An image preview is already loading.")
	}
	defer s.preview.Store(false)
	return doc.PreviewContext(ctx, frame)
}

func (s *Service) ExportImage(ctx context.Context, options imaging.ExportOptions) (bool, error) {
	if !s.edit.TryLock() {
		return false, errors.New("An image operation is already in progress.")
	}
	defer s.edit.Unlock()

	s.mu.RLock()
	doc, source := s.doc, s.path
	s.mu.RUnlock()
	if doc == nil {
		return false, errors.New("Open an image first.")
	}
	ctx, cancel := context.WithCancel(ctx)
	s.mu.Lock()
	s.cancel = cancel
	s.mu.Unlock()
	defer func() {
		cancel()
		s.mu.Lock()
		s.cancel = nil
		s.mu.Unlock()
	}()

	format := doc.Info().Format
	extension := "." + format
	if format == "jpeg" {
		extension = ".jpg"
	}
	name := filepath.Base(source)
	name = strings.TrimSuffix(name, filepath.Ext(name)) + "-crop" + extension
	destination, err := s.host.SaveImage(name, format)
	if err != nil || destination == "" {
		return false, err
	}
	if ctx.Err() != nil {
		return false, nil
	}
	if filepath.Ext(destination) == "" {
		destination += extension
	}
	actualExtension := strings.ToLower(filepath.Ext(destination))
	if actualExtension != extension && (format != "jpeg" || actualExtension != ".jpeg") {
		return false, fmt.Errorf("Use the %s file extension for this image.", extension)
	}
	if _, err := os.Lstat(destination); err == nil {
		return false, errors.New("A file already exists at that location. Choose a new name for the copy.")
	} else if !errors.Is(err, os.ErrNotExist) {
		return false, err
	}

	if err := doc.Export(ctx, destination, options); err != nil {
		if errors.Is(err, context.Canceled) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func (s *Service) CancelExport() {
	s.mu.RLock()
	cancel := s.cancel
	s.mu.RUnlock()
	if cancel != nil {
		cancel()
	}
}
