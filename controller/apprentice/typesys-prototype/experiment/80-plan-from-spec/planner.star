spec = tools.cat(words(received.goal, "spec.md"))
if spec.exit.text != "0":
    give_up()
tree = tools.plan(spec.stdout)
if tree.exit.text != "0":
    give_up()
done(tree.stdout, received.goal, tree.stdout)
