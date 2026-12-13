package sdk

import (
	"strings"
	"testing"

	product "github.com/matrixorigin/moi-go-sdk/v5/product"
	"google.golang.org/protobuf/proto"
)

func TestMigratedPermissionsStayOutsideBusinessData(t *testing.T) {
	for _, message := range []proto.Message{
		&product.Connector{}, &product.ImportTask{}, &product.ExportTask{},
		&product.ExportTaskInfo{}, &product.WorkspaceMember{}, &product.DataTag{},
	} {
		t.Run(string(message.ProtoReflect().Descriptor().Name()), func(t *testing.T) {
			plain, projected := proto.Clone(message), proto.Clone(message)
			if err := parseProductResponse([]byte(`{"code":"OK","data":{"id":"37","name":"resource"}}`), plain, ""); err != nil {
				t.Fatal(err)
			}
			wire := []byte(`{"code":"OK","data":{"id":"37","name":"resource"},"permissions":{"workspace_id":"workspace","effective_role_id":"role","resources":[{"resource_type":"workspace","resource_id":"workspace","allowed_actions":[]}]}}`)
			if err := parseProductResponse(wire, projected, ""); err != nil {
				t.Fatal(err)
			}
			if !proto.Equal(plain, projected) {
				t.Fatal("response permissions changed business data")
			}
			err := parseProductResponse([]byte(`{"code":"OK","data":{"id":"37","allowed_actions":[]}}`), proto.Clone(message), "")
			if err == nil || !strings.Contains(err.Error(), "allowed_actions") {
				t.Fatalf("business permissions must be rejected, got %v", err)
			}
		})
	}
}
