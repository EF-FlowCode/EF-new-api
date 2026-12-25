FROM mysql:8.4.13.1@sha256:2eefa37102820b382a2655dd5f0d3c237dc9e7101881cf8606f0552b134676ac
COPY backup-client.repo /etc/yum.repos.d/mysql-full-client.repo
RUN microdnf remove -y mysql-community-server-minimal \
    && microdnf install -y mysql-community-client-8.4.13.1 python3.11 \
    && microdnf clean all \
    && mysqlbinlog --version
ENTRYPOINT []
CMD ["mysqlbinlog", "--version"]
