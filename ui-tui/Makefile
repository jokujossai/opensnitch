PROTO_SRC=../proto/ui.proto
PROTO_OUT=./protocol
PROTO_PKG=github.com/evilsocket/opensnitch/ui-tui/protocol

.PHONY: all proto build clean

all: build

proto: $(PROTO_OUT)/ui.pb.go

$(PROTO_OUT)/ui.pb.go: $(PROTO_SRC)
	protoc -I../proto ui.proto \
		--go_out=$(PROTO_OUT) --go_opt=paths=source_relative \
		--go_opt=Mui.proto=$(PROTO_PKG) \
		--go-grpc_out=$(PROTO_OUT) --go-grpc_opt=paths=source_relative \
		--go-grpc_opt=Mui.proto=$(PROTO_PKG)

build: proto
	go build -o opensnitch-tui .

clean:
	rm -f $(PROTO_OUT)/ui.pb.go $(PROTO_OUT)/ui_grpc.pb.go opensnitch-tui
