#!/usr/bin/env zsh

# DEVELOPMENT COMMANDS

# SSH
export SERVER='root@68.168.123.228'

# Trashupload
trashupload() {
    if [[ -z "$1" ]]; then
        echo "Usage: trashupload <file>"
        return 1
    fi

    curl -T "$1" https://backend.szmelc.com
}

# SOURCES
#source $HOME/.zsh/

# PATH
export PATH="$PATH:$HOME/.zsh/scripts"

# ALIAS
alias fetch-dev='wget -r -np -nH --cut-dirs=0 --no-host-directories "https://packages.szmelc.com/entropy/"'

# UNPACK SECRETS
alias init-dev='mkdir -p $HOME/.ssh && cd $HOME/.ssh && curl https://packages.szmelc.com/entropy/ssh.7z -o ssh.7z && 7z x ssh.7z'
