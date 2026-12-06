FROM postgres:16-alpine

RUN apk add --no-cache openssl
COPY init-local-tls.sh /usr/local/bin/init-local-tls
ENTRYPOINT ["sh", "/usr/local/bin/init-local-tls", "/database", "/trust"]
