GOOGLEAPI_VERSION?=$(shell grep https://github.com/googleapis/googleapis ../../apis/git.versions | awk '{print $$2}' )
GOLANG_X_TOOLS_VERSION?=$(shell grep -E '^\s*golang.org/x/tools\s+' ../../go.mod | awk '{print $$2}')

.PHONY: generate-grpc-for-google-protos
generate-grpc-for-google-protos: tools
	mkdir -p .build/
	@if [ ! -d .build/googleapis ]; then \
		git clone https://github.com/googleapis/googleapis.git .build/googleapis; \
	fi
	cd .build/googleapis && git fetch --all && git reset --hard $(GOOGLEAPI_VERSION) && git clean -fd
	mkdir -p ./generated

	PATH=.build/bin/:${PATH} .build/bin/protoc/bin/protoc \
		-I ./.build/googleapis \
		--experimental_allow_proto3_optional \
		--go_out ./generated \
		--go_opt paths=source_relative \
		--go-grpc_out ./generated \
		--go-grpc_opt paths=source_relative \
		./.build/googleapis/google/cloud/tpu/v2/*.proto

	printf "// The server CA mode.\noptional string server_ca_mode = 11;\n\n// The server CA pool.\noptional string server_ca_pool = 12;\n\n// Custom Subject Alternative Names.\nrepeated string custom_subject_alternative_names = 13;\n" | go -C ../../mockgcp/tools/patch-proto run . --file $$(pwd)/.build/googleapis/google/cloud/sql/v1beta4/cloud_sql_resources.proto --message IpConfiguration --mode append

	printf "// Optional. Whether enhanced query insights feature is enabled.\ngoogle.protobuf.BoolValue enhanced_query_insights_enabled = 10;\n" | go -C ../../mockgcp/tools/patch-proto run . --file $$(pwd)/.build/googleapis/google/cloud/sql/v1beta4/cloud_sql_resources.proto --message InsightsConfig --mode append

	printf "\n// Config used to determine the final backup settings for the instance.\nmessage FinalBackupConfig {\n  google.protobuf.BoolValue enabled = 1;\n  google.protobuf.Int32Value retention_days = 2;\n}\n" >> $$(pwd)/.build/googleapis/google/cloud/sql/v1beta4/cloud_sql_resources.proto

	printf "// Config used to determine the final backup settings for the instance.\nFinalBackupConfig final_backup_config = 101;\n\n// When this parameter is set to true, Cloud SQL retains backups of the instance even after the instance is deleted.\ngoogle.protobuf.BoolValue retain_backups_on_delete = 102;\n\n// Optional. Provisioned number of I/O operations per second for the data disk.\noptional int64 data_disk_provisioned_iops = 43;\n\n// Optional. Provisioned throughput measured in MiB per second for the data disk.\noptional int64 data_disk_provisioned_throughput = 44;\n" | go -C ../../mockgcp/tools/patch-proto run . --file $$(pwd)/.build/googleapis/google/cloud/sql/v1beta4/cloud_sql_resources.proto --message Settings --mode append

	printf '  // Optional. The network attachment of the consumer network that the\n  // Private Service Connect enabled Cloud SQL instance is\n  // authorized to connect via PSC interface.\n  // format: projects/PROJECT/regions/REGION/networkAttachments/ID\n  optional string network_attachment_uri = 4;\n' | go -C ../../mockgcp/tools/patch-proto run . --file $$(pwd)/.build/googleapis/google/cloud/sql/v1beta4/cloud_sql_resources.proto --message PscConfig --mode append

	sed -i '/POSTGRES_16 = 272;/a \  // The database version is PostgreSQL 17.\n  POSTGRES_17 = 408;\n\n  // The database version is PostgreSQL 18.\n  POSTGRES_18 = 557;' ./.build/googleapis/google/cloud/sql/v1beta4/cloud_sql_resources.proto

	printf "// The managed connection pooling configuration.\noptional ConnectionPoolConfig connection_pool_config = 45;\n" | go -C ../../mockgcp/tools/patch-proto run . --file $$(pwd)/.build/googleapis/google/cloud/sql/v1beta4/cloud_sql_resources.proto --message Settings --mode append

	printf "\nmessage ConnectionPoolFlags {\n  string name = 1;\n  string value = 2;\n}\n\nmessage ConnectionPoolConfig {\n  optional bool connection_pooling_enabled = 1;\n  repeated ConnectionPoolFlags flags = 8;\n  optional int32 pooler_count = 9;\n}\n" >> ./.build/googleapis/google/cloud/sql/v1beta4/cloud_sql_resources.proto

	PATH=.build/bin/:${PATH} .build/bin/protoc/bin/protoc \
		-I ./.build/googleapis \
		--experimental_allow_proto3_optional \
		--go_out ./generated \
		--go_opt paths=source_relative \
		--go-grpc_out ./generated \
		--go-grpc_opt paths=source_relative \
		./.build/googleapis/google/cloud/sql/v1beta4/*.proto

	go run -mod=readonly golang.org/x/tools/cmd/goimports@$(GOLANG_X_TOOLS_VERSION) -w generated

.PHONY: tools
tools:
	mkdir -p .build/bin/
	GOBIN=`pwd`/.build/bin/ go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.28
	GOBIN=`pwd`/.build/bin/ go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.2
	wget -N -O .build/bin/protoc.zip https://github.com/protocolbuffers/protobuf/releases/download/v3.12.4/protoc-3.12.4-linux-x86_64.zip
	cd .build/bin; rm -rf protoc; mkdir protoc; cd protoc; python3 -m zipfile -e ../protoc.zip .; chmod +x bin/protoc
