# Given anything that is not a number (at boot, this text itself), begin at 0. Otherwise add 1.
given=$(cat)
case $given in
'' | *[!0-9]*) echo 0 ;;
*) echo $((given + 1)) ;;
esac
