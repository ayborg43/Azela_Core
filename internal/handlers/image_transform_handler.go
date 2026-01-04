package handlers

import (
	"bytes"
	"fmt"
	"image"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gospabase/internal/storage"
)

// ImageTransformHandler handles image transformation API requests
type ImageTransformHandler struct {
	imageTransformService *storage.ImageTransformService
	storageService        *storage.StorageService
}

// NewImageTransformHandler creates a new image transformation handler
func NewImageTransformHandler(imageTransformService *storage.ImageTransformService, storageService *storage.StorageService) *ImageTransformHandler {
	return &ImageTransformHandler{
		imageTransformService: imageTransformService,
		storageService:        storageService,
	}
}

// TransformImageFromStorage handles transforming an image stored in our system
func (h *ImageTransformHandler) TransformImageFromStorage(c *gin.Context) {
	bucketName := c.Param("bucket_name")
	filePath := c.Param("file_path")
	
	// Check if file exists and user has access
	file, err := h.storageService.GetFile(bucketName, filePath)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	
	// Check if file is an image
	if !strings.HasPrefix(file.ContentType, "image/") {
		c.JSON(http.StatusBadRequest, gin.H{"error": "File is not an image"})
		return
	}
	
	// Parse query parameters for transformations
	queryParams := make(map[string]string)
	for key, values := range c.Request.URL.Query() {
		if len(values) > 0 {
			queryParams[key] = values[0]
		}
	}
	
	// Get original image from storage
	originalImage, err := h.storageService.GetFileContent(bucketName, filePath)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Failed to retrieve image: %v", err)})
		return
	}
	
	// Apply transformations
	transformedImage, mimeType, err := h.imageTransformService.ProcessImageTransformation(originalImage, queryParams)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Failed to transform image: %v", err)})
		return
	}
	
	// Set content type and return transformed image
	c.Data(http.StatusOK, mimeType, transformedImage)
}

// TransformImageFromURL handles transforming an image from a URL
func (h *ImageTransformHandler) TransformImageFromURL(c *gin.Context) {
	var req struct {
		URL string `json:"url" binding:"required,url"`
	}
	
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	
	// Parse query parameters for transformations
	queryParams := make(map[string]string)
	for key, values := range c.Request.URL.Query() {
		if len(values) > 0 {
			queryParams[key] = values[0]
		}
	}
	
	// Apply transformations
	transformedImage, mimeType, err := h.imageTransformService.ProcessImageTransformation([]byte{}, queryParams)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Failed to transform image: %v", err)})
		return
	}
	
	// For URL transformations, we need to fetch the image first
	transformedImage, mimeType, err = h.imageTransformService.TransformImageFromURL(req.URL, transformOptionsFromQuery(queryParams))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Failed to transform image: %v", err)})
		return
	}
	
	// Set content type and return transformed image
	c.Data(http.StatusOK, mimeType, transformedImage)
}

// GetImageMetadata returns metadata about an image
func (h *ImageTransformHandler) GetImageMetadata(c *gin.Context) {
	bucketName := c.Param("bucket_name")
	filePath := c.Param("file_path")
	
	// Check if file exists and user has access
	_, err := h.storageService.GetFile(bucketName, filePath)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	
	// Get original image from storage
	originalImage, err := h.storageService.GetFileContent(bucketName, filePath)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Failed to retrieve image: %v", err)})
		return
	}
	
	// Decode image to get metadata
	img, format, err := image.DecodeConfig(bytes.NewReader(originalImage))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Failed to decode image: %v", err)})
		return
	}
	
	c.JSON(http.StatusOK, gin.H{
		"width":  img.Width,
		"height": img.Height,
		"format": format,
		"size":   len(originalImage),
	})
}

// transformOptionsFromQuery converts query parameters to ImageTransformOptions
func transformOptionsFromQuery(queryParams map[string]string) storage.ImageTransformOptions {
	options := storage.ImageTransformOptions{}
	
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
	
	return options
}