FROM phusion/baseimage

RUN apt-get update
RUN apt-get install -y git

RUN curl -SL https://storage.googleapis.com/golang/go1.9.2.linux-amd64.tar.gz | tar -xzC /usr/local

ADD . /root/code/src/github.com/composit/slowmo/cli
RUN echo "export PATH=$PATH:/usr/local/go/bin:/root/code/bin" >> ~/.bashrc
RUN echo "export GOPATH=/root/code" >> ~/.bashrc
RUN echo "alias gt='go test -v ./cmd/... ./pkg/...'" >> ~/.bashrc
RUN GOPATH=/root/code /usr/local/go/bin/go get -u github.com/golang/dep/cmd/dep
RUN GOPATH=/root/code /usr/local/go/bin/go get -u github.com/spf13/cobra/cobra

WORKDIR /root/code/src/github.com/composit/slowmo/cli

CMD /bin/bash
