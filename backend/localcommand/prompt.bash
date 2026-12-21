# One-shot startup hook. Keep login_shell set. Login Bash ignores --rcfile.
unset PROMPT_COMMAND
if [[ ${_GOTTY_PREVIOUS_HOOK+x} ]]; then
    export PROMPT_COMMAND="$_GOTTY_PREVIOUS_HOOK"
    unset _GOTTY_PREVIOUS_HOOK
fi
__gotty_exe=$_GOTTY_RENDERER
__gotty_config=$_GOTTY_PROMPT_CONFIG
__gotty_style=$_GOTTY_STYLE
unset _GOTTY_STYLE
unset _GOTTY_RENDERER _GOTTY_PROMPT_CONFIG
if [[ ${_GOTTY_HISTORY+x} ]]; then
    export HISTFILE=$_GOTTY_HISTORY
    unset _GOTTY_HISTORY
else
    export -n HISTFILE
    HISTFILE=${HOME:+$HOME/.bash_history}
fi
if shopt -q login_shell; then
    if [[ -r /etc/profile ]]; then . /etc/profile; fi
    for __gotty_file in .bash_profile .bash_login .profile; do
        if [[ -n ${HOME-} && -f ${HOME-}/$__gotty_file && -r ${HOME-}/$__gotty_file ]]; then
            . "$HOME/$__gotty_file"
            break
        fi
    done
    unset __gotty_file
else
    if [[ -r /etc/bash.bashrc ]]; then . /etc/bash.bashrc; fi
    if [[ -n ${HOME-} && -r ${HOME-}/.bashrc ]]; then . "$HOME/.bashrc"; fi
fi

if [[ -o history && -n ${HISTFILE-} && -f $HISTFILE && -r $HISTFILE ]]; then
    builtin history -r
fi

# Keep custom themes in auto mode. Only replace known stock prompts.
if [[ $__gotty_style == auto ]]; then
    case ${PS1-} in
        '\s-\v\$ '| '\u@\h:\w\$ '| '\u@\h \W\$ '| '[\u@\h \W]\$ '| \
        '${debian_chroot:+($debian_chroot)}\u@\h:\w\$ '| \
        '\[\e]0;${debian_chroot:+($debian_chroot)}\u@\h: \w\a\]${debian_chroot:+($debian_chroot)}\u@\h:\w\$ ') ;;
        *) unset __gotty_config __gotty_exe ;;
    esac
fi
unset __gotty_style
if [[ -n ${__gotty_config-} ]] && shopt -q promptvars; then
    # Expand at display time. Data printed by the helper is never shell code.
    PS1='$("$__gotty_exe" --internal-render-prompt "$__gotty_config" "$?" "${COLUMNS:-80}" || printf "> ")'
fi
