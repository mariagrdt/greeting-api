from flask import Flask, request, abort


app = Flask(__name__)

@app.route("/hello")
def hello_world():
    firstname = request.args.get("firstname")
    lastname = request.args.get("lastname")

    if not firstname or not lastname:
        abort(400)
    return f"Hello {firstname} {lastname}!"