# portowner completions for fish: portowner completion fish > ~/.config/fish/completions/portowner.fish

# Asks the portowner binary for completions and turns its `value:description`
# lines into fish's tab-separated form.
function __portowner_complete
    set -l args (commandline -opc)[2..-1]
    set -l current (commandline -ct)
    if string match -q -- '-*' $current
        set -a args $current
    end
    command portowner $args --generate-shell-completion 2>/dev/null |
        string replace -r -- '^([^:]+):' '$1'\t
end

complete -c portowner -e
complete -c portowner -f -a '(__portowner_complete)'
