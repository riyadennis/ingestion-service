module github.com/riyadennis/ingestion-service

go 1.26.0

require (
	github.com/99designs/gqlgen v0.17.89
	github.com/aws/aws-sdk-go-v2 v1.51.4
	github.com/aws/aws-sdk-go-v2/config v1.34.5
	github.com/aws/aws-sdk-go-v2/service/bedrockruntime v1.66.5
	github.com/go-chi/chi/v5 v5.5.0
	github.com/go-chi/cors v1.2.2
	github.com/jackc/pgx/v5 v5.14.1
	github.com/ledongthuc/pdf v0.0.0-20261209143936-5d80f2d4399e
	github.com/minio/minio-go/v7 v7.4.1
	github.com/pgvector/pgvector-go v0.4.1
	github.com/pgvector/pgvector-go/pgx v0.4.1
	github.com/riyadennis/identity-server v1.0.0
	github.com/sirupsen/logrus v1.10.2
	github.com/spf13/cobra v1.10.2
	github.com/stretchr/testify v1.12.1
	github.com/vektah/gqlparser/v2 v2.5.67
	golang.org/x/time v0.16.0
	google.golang.org/grpc v1.86.0
)

require (
	github.com/agnivade/levenshtein v1.2.2 // indirect
	github.com/aws/aws-sdk-go-v2/aws/protocol/eventstream v1.8.4 // indirect
	github.com/aws/aws-sdk-go-v2/credentials v1.22.5 // indirect
	github.com/aws/aws-sdk-go-v2/feature/ec2/imds v1.20.19 // indirect
	github.com/aws/aws-sdk-go-v2/internal/configsources v1.5.22 // indirect
	github.com/aws/aws-sdk-go-v2/internal/endpoints/v2 v2.8.22 // indirect
	github.com/aws/aws-sdk-go-v2/internal/v4a v1.5.22 // indirect
	github.com/aws/aws-sdk-go-v2/service/internal/accept-encoding v1.13.34 // indirect
	github.com/aws/aws-sdk-go-v2/service/internal/presigned-url v1.14.22 // indirect
	github.com/aws/aws-sdk-go-v2/service/signin v1.16.5 // indirect
	github.com/aws/aws-sdk-go-v2/service/sso v1.41.5 // indirect
	github.com/aws/aws-sdk-go-v2/service/ssooidc v1.46.5 // indirect
	github.com/aws/aws-sdk-go-v2/service/sts v1.57.5 // indirect
	github.com/aws/smithy-go v1.33.1 // indirect
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	github.com/dustin/go-humanize v1.0.1 // indirect
	github.com/go-sql-driver/mysql v1.6.0 // indirect
	github.com/go-viper/mapstructure/v2 v2.5.0 // indirect
	github.com/goccy/go-yaml v1.19.2 // indirect
	github.com/golang-jwt/jwt/v5 v5.3.0 // indirect
	github.com/golang-migrate/migrate v3.5.4+incompatible // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/gorilla/websocket v1.5.0 // indirect
	github.com/hashicorp/golang-lru/v2 v2.0.7 // indirect
	github.com/inconshreveable/mousetrap v1.1.0 // indirect
	github.com/jackc/pgpassfile v1.0.0 // indirect
	github.com/jackc/pgservicefile v0.0.0-20240606120523-5a60cdf6a761 // indirect
	github.com/jackc/puddle/v2 v2.2.4 // indirect
	github.com/klauspost/compress v1.19.2 // indirect
	github.com/klauspost/cpuid/v2 v2.4.0 // indirect
	github.com/klauspost/crc32 v1.3.0 // indirect
	github.com/minio/crc64nvme v1.1.1 // indirect
	github.com/minio/md5-simd v1.1.2 // indirect
	github.com/philhofer/fwd v1.2.0 // indirect
	github.com/rs/xid v1.6.0 // indirect
	github.com/sosodev/duration v1.4.0 // indirect
	github.com/spf13/pflag v1.0.10 // indirect
	github.com/tinylib/msgp v1.6.4 // indirect
	github.com/urfave/cli/v3 v3.7.0 // indirect
	github.com/x448/float16 v0.8.4 // indirect
	github.com/zeebo/xxh3 v1.1.0 // indirect
	go.yaml.in/yaml/v3 v3.0.6 // indirect
	golang.org/x/crypto v0.57.0 // indirect
	golang.org/x/mod v0.41.0 // indirect
	golang.org/x/net v0.60.0 // indirect
	golang.org/x/sync v0.23.0 // indirect
	golang.org/x/sys v0.48.0 // indirect
	golang.org/x/text v0.42.0 // indirect
	golang.org/x/tools v0.50.0 // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20260921155816-b14227669459 // indirect
	google.golang.org/protobuf v1.36.12 // indirect
	gopkg.in/ini.v1 v1.67.3 // indirect
)

//replace github.com/riyadennis/identity-server => /Users/riyadennis/go/src/github.com/riyadennis/identity-server

tool github.com/99designs/gqlgen
