# prt completions for fish: prt completion fish > ~/.config/fish/completions/prt.fish

# Asks the prt binary for completions and turns its `value:description`
# lines into fish's tab-separated form.
function __prt_complete
    set -l args (commandline -opc)[2..-1]
    set -l current (commandline -ct)
    if string match -q -- '-*' $current
        set -a args $current
    end
    command prt $args --generate-shell-completion 2>/dev/null |
        string replace -r -- '^([^:]+):' '$1'\t
end

complete -c prt -e
complete -c prt -f -a '(__prt_complete)'
