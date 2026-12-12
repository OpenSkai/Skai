listing = tools.ls()
if listing.exit.text != "0":
    give_up()
done(listing.stdout, received.goal, listing.stdout)
