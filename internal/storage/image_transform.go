package storage

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/disintegration/imaging"
	"github.com/jackc/pgx/v5/pgxpool"
	"gospabase/internal/database"
)

// ImageTransformOptions represents options for image transformation
type ImageTransformOptions struct {
	Width       int    `json:"width,omitempty"`
	Height      int    `json:"height,omitempty"`
	Quality     int    `json:"quality,omitempty"` // 1-100
	Format      string `json:"format,omitempty"`  // "jpeg", "png", "webp"
	ResizeMode  string `json:"resize_mode,omitempty"` // "fill", "fit", "stretch", "crop"
	Blur        int    `json:"blur,omitempty"`        // 0-100
	Brightness  int    `json:"brightness,omitempty"`  // -100 to 100
	Contrast    int    `json:"contrast,omitempty"`    // -100 to 100
	Rotate      int    `json:"rotate,omitempty"`      // -360 to 360
	Flip        string `json:"flip,omitempty"`        // "h" for horizontal, "v" for vertical
	Opacity     int    `json:"opacity,omitempty"`     // 0-100
	Sharpen     int    `json:"sharpen,omitempty"`     // 0-100
}

// ImageTransformService provides image transformation services
type ImageTransformService struct {
	db *pgxpool.Pool
}

// NewImageTransformService creates a new image transformation service
func NewImageTransformService() *ImageTransformService {
	return &ImageTransformService{
		db: database.DB,
	}
}

// TransformImage applies transformations to an image
func (i *ImageTransformService) TransformImage(imageData []byte, options ImageTransformOptions) ([]byte, string, error) {
	// Decode the original image
	img, format, err := image.Decode(bytes.NewReader(imageData))
	if err != nil {
		return nil, "", fmt.Errorf("failed to decode image: %v", err)
	}

	// Apply transformations in order
	transformedImg := img

	// Apply rotation
	if options.Rotate != 0 {
		angle := float64(options.Rotate)
		transformedImg = imaging.Rotate(transformedImg, angle, nil)
	}

	// Apply flip
	if options.Flip != "" {
		switch strings.ToLower(options.Flip) {
		case "h":
			transformedImg = imaging.FlipH(transformedImg)
		case "v":
			transformedImg = imaging.FlipV(transformedImg)
		}
	}

	// Apply resize
	if options.Width > 0 || options.Height > 0 {
		var resizedImg *image.NRGBA
		
		switch strings.ToLower(options.ResizeMode) {
		case "fill":
			// Resize to fill dimensions, potentially cropping
			resizedImg = imaging.Fill(transformedImg, options.Width, options.Height, imaging.Center, imaging.Lanczos)
		case "crop":
			// Crop to exact dimensions
			_ = transformedImg.Bounds() // Use the bounds to verify image size if needed
			transformedImg = imaging.CropAnchor(transformedImg, options.Width, options.Height, imaging.Center)
			resizedImg = imaging.Resize(transformedImg, options.Width, options.Height, imaging.Lanczos)
		case "stretch":
			// Stretch to fit dimensions
			resizedImg = imaging.Resize(transformedImg, options.Width, options.Height, imaging.Lanczos)
		default: // "fit" or default
			// Resize to fit within dimensions, maintaining aspect ratio
			resizedImg = imaging.Fit(transformedImg, options.Width, options.Height, imaging.Lanczos)
		}
		
		transformedImg = resizedImg
	}

	// Apply brightness
	if options.Brightness != 0 {
		brightness := float64(options.Brightness) / 100.0
		transformedImg = imaging.AdjustBrightness(transformedImg, brightness*100)
	}

	// Apply contrast
	if options.Contrast != 0 {
		contrast := float64(options.Contrast) / 100.0
		transformedImg = imaging.AdjustContrast(transformedImg, contrast*100)
	}

	// Apply blur
	if options.Blur > 0 {
		blurRadius := float64(options.Blur) / 10.0
		transformedImg = imaging.Blur(transformedImg, blurRadius)
	}

	// Apply sharpen
	if options.Sharpen > 0 {
		sharpenFactor := float64(options.Sharpen) / 10.0
		transformedImg = imaging.Sharpen(transformedImg, sharpenFactor)
	}

	// Determine output format
	outputFormat := format
	if options.Format != "" {
		outputFormat = strings.ToLower(options.Format)
	}

	// Encode the transformed image
	var buf bytes.Buffer
	var mimeType string

	switch strings.ToLower(outputFormat) {
	case "jpeg", "jpg":
		quality := options.Quality
		if quality == 0 {
			quality = 80 // Default quality
		}
		if quality < 1 {
			quality = 1
		}
		if quality > 100 {
			quality = 100
		}
		
		err = jpeg.Encode(&buf, transformedImg, &jpeg.Options{Quality: quality})
		mimeType = "image/jpeg"
	case "png":
		err = png.Encode(&buf, transformedImg)
		mimeType = "image/png"
	default: // Default to original format
		switch format {
		case "jpeg", "jpg":
			quality := options.Quality
			if quality == 0 {
				quality = 80 // Default quality
			}
			if quality < 1 {
				quality = 1
			}
			if quality > 100 {
				quality = 100
			}
			err = jpeg.Encode(&buf, transformedImg, &jpeg.Options{Quality: quality})
			mimeType = "image/jpeg"
		case "png":
			err = png.Encode(&buf, transformedImg)
			mimeType = "image/png"
		default:
			return nil, "", fmt.Errorf("unsupported image format: %s", format)
		}
	}

	if err != nil {
		return nil, "", fmt.Errorf("failed to encode transformed image: %v", err)
	}

	return buf.Bytes(), mimeType, nil
}

// TransformImageFromURL fetches an image from a URL and applies transformations
func (i *ImageTransformService) TransformImageFromURL(imageURL string, options ImageTransformOptions) ([]byte, string, error) {
	// Fetch the image from the URL
	resp, err := http.Get(imageURL)
	if err != nil {
		return nil, "", fmt.Errorf("failed to fetch image from URL: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("failed to fetch image: HTTP %d", resp.StatusCode)
	}

	imageData, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, "", fmt.Errorf("failed to read image data: %v", err)
	}

	return i.TransformImage(imageData, options)
}

// TransformImageFromStorage transforms an image stored in our storage system
func (i *ImageTransformService) TransformImageFromStorage(storageService *StorageService, bucketName, filePath string, options ImageTransformOptions) ([]byte, string, error) {
	// Get the file from storage
	imageData, err := storageService.GetFileContent(bucketName, filePath)
	if err != nil {
		return nil, "", fmt.Errorf("failed to get image from storage: %v", err)
	}

	return i.TransformImage(imageData, options)
}

// GetTransformedImagePath generates a path for a transformed image based on options
func (i *ImageTransformService) GetTransformedImagePath(originalPath string, options ImageTransformOptions) string {
	ext := filepath.Ext(originalPath)
	base := strings.TrimSuffix(originalPath, ext)
	
	// Build query string from options
	var params []string
	if options.Width > 0 {
		params = append(params, fmt.Sprintf("w=%d", options.Width))
	}
	if options.Height > 0 {
		params = append(params, fmt.Sprintf("h=%d", options.Height))
	}
	if options.Quality > 0 {
		params = append(params, fmt.Sprintf("q=%d", options.Quality))
	}
	if options.Format != "" {
		params = append(params, fmt.Sprintf("f=%s", options.Format))
	}
	if options.ResizeMode != "" {
		params = append(params, fmt.Sprintf("m=%s", options.ResizeMode))
	}
	if options.Blur > 0 {
		params = append(params, fmt.Sprintf("blur=%d", options.Blur))
	}
	if options.Brightness != 0 {
		params = append(params, fmt.Sprintf("bri=%d", options.Brightness))
	}
	if options.Contrast != 0 {
		params = append(params, fmt.Sprintf("con=%d", options.Contrast))
	}
	if options.Rotate != 0 {
		params = append(params, fmt.Sprintf("rot=%d", options.Rotate))
	}
	if options.Flip != "" {
		params = append(params, fmt.Sprintf("flip=%s", options.Flip))
	}
	if options.Opacity != 0 {
		params = append(params, fmt.Sprintf("op=%d", options.Opacity))
	}
	if options.Sharpen > 0 {
		params = append(params, fmt.Sprintf("sharp=%d", options.Sharpen))
	}
	
	if len(params) == 0 {
		// No transformations, return original path
		return originalPath
	}
	
	// Create transformed path
	transformedPath := fmt.Sprintf("%s__%s%s", base, strings.Join(params, "_"), ext)
	return transformedPath
}

// CreateImageTransformCache creates a cache for transformed images
func (i *ImageTransformService) CreateImageTransformCache() error {
	// In a real implementation, you would create a cache table or use Redis
	// For this implementation, we'll just return nil
	return nil
}

// ProcessImageTransformation processes an image transformation request
func (i *ImageTransformService) ProcessImageTransformation(imageData []byte, queryParams map[string]string) ([]byte, string, error) {
	// Parse query parameters into transformation options
	options := ImageTransformOptions{}
	
	if widthStr := queryParams["w"]; widthStr != "" {
		if width, err := strconv.Atoi(widthStr); err == nil {
			options.Width = width
		}
	}
	
	if heightStr := queryParams["h"]; heightStr != "" {
		if height, err := strconv.Atoi(heightStr); err == nil {
			options.Height = height
		}
	}
	
	if qualityStr := queryParams["q"]; qualityStr != "" {
		if quality, err := strconv.Atoi(qualityStr); err == nil {
			options.Quality = quality
		}
	}
	
	if format := queryParams["f"]; format != "" {
		options.Format = format
	}
	
	if mode := queryParams["m"]; mode != "" {
		options.ResizeMode = mode
	}
	
	if blurStr := queryParams["blur"]; blurStr != "" {
		if blur, err := strconv.Atoi(blurStr); err == nil {
			options.Blur = blur
		}
	}
	
	if brightnessStr := queryParams["bri"]; brightnessStr != "" {
		if brightness, err := strconv.Atoi(brightnessStr); err == nil {
			options.Brightness = brightness
		}
	}
	
	if contrastStr := queryParams["con"]; contrastStr != "" {
		if contrast, err := strconv.Atoi(contrastStr); err == nil {
			options.Contrast = contrast
		}
	}
	
	if rotateStr := queryParams["rot"]; rotateStr != "" {
		if rotate, err := strconv.Atoi(rotateStr); err == nil {
			options.Rotate = rotate
		}
	}
	
	if flip := queryParams["flip"]; flip != "" {
		options.Flip = flip
	}
	
	if opacityStr := queryParams["op"]; opacityStr != "" {
		if opacity, err := strconv.Atoi(opacityStr); err == nil {
			options.Opacity = opacity
		}
	}
	
	if sharpenStr := queryParams["sharp"]; sharpenStr != "" {
		if sharpen, err := strconv.Atoi(sharpenStr); err == nil {
			options.Sharpen = sharpen
		}
	}
	
	return i.TransformImage(imageData, options)
}