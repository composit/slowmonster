FROM debian:buster

RUN apt-get update
RUN apt-get install -y git

RUN curl -SL https://dl.google.com/go/go1.11.1.linux-amd64.tar.gz | tar -xzC /usr/local

ADD . /root/code/cli
RUN echo "export PATH=$PATH:/usr/local/go/bin:/root/go/bin" >> ~/.bashrc
RUN /usr/local/go/bin/go get -u github.com/spf13/cobra/cobra

WORKDIR /root/code/cli

CMD /bin/bash
