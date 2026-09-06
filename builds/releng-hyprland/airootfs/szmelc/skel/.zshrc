# Enable Powerlevel10k instant prompt. Should stay close to the top of ~/.zshrc.
# Initialization code that may require console input (password prompts, [y/n]
# confirmations, etc.) must go above this block; everything else may go below.
if [[ -r "${XDG_CACHE_HOME:-$HOME/.cache}/p10k-instant-prompt-${(%):-%n}.zsh" ]]; then
  source "${XDG_CACHE_HOME:-$HOME/.cache}/p10k-instant-prompt-${(%):-%n}.zsh"
fi

if [[ -f "/opt/homebrew/bin/brew" ]] then
  # If you're using macOS, you'll want this enabled
  eval "$(/opt/homebrew/bin/brew shellenv)"
fi

# Set the directory we want to store zinit and plugins
ZINIT_HOME="${XDG_DATA_HOME:-${HOME}/.local/share}/zinit/zinit.git"

# Download Zinit, if it's not there yet
if [ ! -d "$ZINIT_HOME" ]; then
   mkdir -p "$(dirname $ZINIT_HOME)"
   git clone https://github.com/zdharma-continuum/zinit.git "$ZINIT_HOME"
fi

# Source/Load zinit
source "${ZINIT_HOME}/zinit.zsh"

# Add in Powerlevel10k
zinit ice depth=1; zinit light romkatv/powerlevel10k

# Add in zsh plugins
zinit light zsh-users/zsh-syntax-highlighting
zinit light zsh-users/zsh-completions
zinit light zsh-users/zsh-autosuggestions
zinit light Aloxaf/fzf-tab

# Add in snippets
zinit snippet OMZP::git
zinit snippet OMZP::sudo
zinit snippet OMZP::archlinux
zinit snippet OMZP::aws
zinit snippet OMZP::kubectl
zinit snippet OMZP::kubectx
zinit snippet OMZP::command-not-found

# Load completions
autoload -Uz compinit && compinit

zinit cdreplay -q

# To customize prompt, run `p10k configure` or edit ~/.p10k.zsh.
[[ ! -f ~/.p10k.zsh ]] || source ~/.p10k.zsh

# Keybindings
bindkey -e
bindkey '^p' history-search-backward
bindkey '^n' history-search-forward
bindkey '^[w' kill-region

# History
HISTSIZE=5000
HISTFILE=~/.zsh_history
SAVEHIST=$HISTSIZE
HISTDUP=erase
setopt appendhistory
setopt sharehistory
setopt hist_ignore_space
setopt hist_ignore_all_dups
setopt hist_save_no_dups
setopt hist_ignore_dups
setopt hist_find_no_dups

# Completion styling
zstyle ':completion:*' matcher-list 'm:{a-z}={A-Za-z}'
zstyle ':completion:*' list-colors "${(s.:.)LS_COLORS}"
zstyle ':completion:*' menu no
zstyle ':fzf-tab:complete:cd:*' fzf-preview 'ls --color $realpath'
zstyle ':fzf-tab:complete:__zoxide_z:*' fzf-preview 'ls --color $realpath'

# SHUT UP
typeset -g POWERLEVEL9K_INSTANT_PROMPT=quiet

# ===================== SZMELC ===============
# Aliases
alias ls='ls --color'
alias vim='nvim'
alias c='clear'

# Shell integrations
[ -f ~/.fzf.zsh ] && source ~/.fzf.zsh
eval "$(zoxide init --cmd cd zsh)"

# ZOXIDE CD = Z
eval "$(zoxide init zsh)"
alias cd='z'

# Better cat
alias cat='highlight -O ansi --style=molokai'
# Better ls
eval "$(dircolors -b ~/.dircolors)"
alias ls='ls --color=auto --group-directories-first'

# Man Syntax Highlight
export LESS_TERMCAP_mb=$'\e[1;31m'  # Red
export LESS_TERMCAP_md=$'\e[1;35m'  # Magenta
export LESS_TERMCAP_me=$'\e[0m'     # Reset
export LESS_TERMCAP_se=$'\e[0m'     # Reset
export LESS_TERMCAP_so=$'\e[1;44;33m' # Yellow on blue
export LESS_TERMCAP_ue=$'\e[0m'     # Reset
export LESS_TERMCAP_us=$'\e[1;32m'  # Green

# HYPRLAND
# source ~/.config/zshrc.d/auto-Hypr.sh
export EDITOR=nano
export VISUAL=nano
# Midnight color palette
export MIDNIGHT_BG="#1e1e2e"
export MIDNIGHT_BG_ALT="#232339"
export MIDNIGHT_FG="#ffffff"
export MIDNIGHT_ACCENT="#7aa2f7"
export MIDNIGHT_ACCENT_ALT="#b4befe"
export MIDNIGHT_BORDER="#313244"
export MIDNIGHT_GRAY="#6c7086"
export MIDNIGHT_ALERT="#f38ba8"
export MIDNIGHT_SUCCESS="#a6e3a1"
export MIDNIGHT_WARNING="#f9e2af"
export MIDNIGHT_CURSOR="#f5e0dc"

# ======= EXTRAS 
# clock
clock() {
  cmd="figlet"
  args=()
  fmt="%H:%M"
  while [[ $# -gt 0 ]]; do
    case $1 in
      -t|--toilet)
        cmd="toilet"
        shift
        ;;
      -s|--seconds)
        fmt="%H:%M:%S"
        shift
        ;;
      *)
        args+=("$1")
        shift
        ;;
    esac
  done
  while true; do
    clear
    tput civis
    out="$(date +"$fmt" | $cmd "${args[@]}")"
    rows=$(echo "$out" | wc -l)
    cols=$(echo "$out" | head -n1 | wc -c)
    term_rows=$(tput lines)
    term_cols=$(tput cols)
    pad_top=$(( (term_rows - rows) / 2 ))
    pad_left=$(( (term_cols - cols) / 2 ))
    for ((i=0; i<pad_top; i++)); do echo; done
    echo "$out" | while IFS= read -r line; do
      printf "%*s%s\n" $pad_left "" "$line"
    done
    sleep 1
  done
  tput cnorm
}

# Open file in nano but first remove its contents
alias newf='f() { : > "$1" && nano "$1"; }; f'

# FZF - FUZZYFINDER INTEGRATION
# Feed the output of fd into fzf
# fd --type f --strip-cwd-prefix | fzf
# Setting fd as the default source for fzf
export FZF_DEFAULT_COMMAND='fd --type f --strip-cwd-prefix'
# To apply the command to CTRL-T as well
export FZF_CTRL_T_COMMAND="$FZF_DEFAULT_COMMAND"
alias fzx="fd --type f --strip-cwd-prefix | fzf"

# PLUGINS FOR ZSH
source $HOME/.dev/devel.zsh
