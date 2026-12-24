# Building the guest

Use an empty staging directory on the Apple Silicon host. Download a trusted Alpine Linux 3.23 aarch64 netboot vmlinuz-virt as kernel and the official main/aarch64/APKINDEX.tar.gz. Verify the release sources before building. Extract APKINDEX as index. fetch.py checks the package control digest against that index and the payload against each control record. It does not authenticate the index itself.

From the Go module root, use the following commands with absolute paths for STAGE and OUTPUT. Build to a separate directory and verify before installing the three output files under data/botvm.

```sh
ROOT=$PWD
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -ldflags="-s -w" -o "$STAGE/init" deploy/botvm/init_linux.go
(cd "$STAGE" && python3 "$ROOT/deploy/botvm/fetch.py" && python3 "$ROOT/deploy/botvm/build.py" "$OUTPUT")
TEST_BOTVM="$OUTPUT" go test -count=1 ./internal/botvm -run '^TestGuest$'
```

Use the same repository’s Python-bot.zip and Node-bot.zip examples in the server root for TestUploadedExamples. The Linux kernel and Alpine packages retain their respective licenses. Keep the original version and source records if redistributing.
