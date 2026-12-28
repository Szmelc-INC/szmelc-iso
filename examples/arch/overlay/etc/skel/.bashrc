# SzmelcISO — skel .bashrc (mapped via [[files]])
[[ $- != *i* ]] && return

alias ls='ls --color=auto'
alias grep='grep --color=auto'
alias ll='ls -lah'

PS1='\[\e[1;35m\]szmelc\[\e[0m\]:\[\e[1;34m\]\w\[\e[0m\]\$ '

echo "Welcome to SzmelcOS — run 'szmelc-hello' to say hi."
