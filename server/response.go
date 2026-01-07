package server

import (
	"encoding/xml"
	"net/http"

	"github.com/jpittis/simss/protocol"
)

const (
	contentTypeXML = "application/xml"
	requestID      = "SIMSS000000000000000"
)

func writeXML(w http.ResponseWriter, statusCode int, v interface{}) {
	w.Header().Set("Content-Type", contentTypeXML)
	w.Header().Set("x-amz-request-id", requestID)
	w.WriteHeader(statusCode)
	w.Write([]byte(xml.Header))
	xml.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, code, message string, statusCode int, resource string) {
	resp := protocol.ErrorResponse{
		Code:      code,
		Message:   message,
		Resource:  resource,
		RequestID: requestID,
	}
	writeXML(w, statusCode, resp)
}

func httpStatusForError(code string) int {
	switch code {
	case "NoSuchBucket", "NoSuchKey":
		return http.StatusNotFound
	case "BucketAlreadyExists", "BucketNotEmpty":
		return http.StatusConflict
	case "InvalidBucketName":
		return http.StatusBadRequest
	default:
		return http.StatusInternalServerError
	}
}
