# Consistency check for the Hunter Biden laptop news story.
#
# This file is a 2-register Minsky program. It tests one constraint on
# one reading of the public record. A halt is a satisfying assignment.
# The branch that would set both bits loops, so that assignment has no
# model. The verdict is about this constraint, not about any person.
#
# Bits:
#   A auth    some published emails were reported in March 2022 to pass
#             cryptographic authentication
#   B forged  those emails are not authentic messages
#
# Constraint: not (auth and forged). An authenticated message is not
# also a forgery.
#
# Assignment taken from the public story:
#   auth = 1. March 2022 reporting says some emails authenticated.
#   forged = 0. The 19 October 2020 letter says the story has the
#   earmarks of a Russian information operation and that its signers
#   have no evidence. Earmarks are not encoded as forged.
#
# From blank registers the program sets auth, sees that forged is unset,
# and halts at A=1, B=0. That halt is the consistent assignment.

question consistent
register a auth
register b forged

milestone partial_email_auth_2022_03
milestone letter_earmarks_2020_10_19
milestone letter_no_evidence_2020_10_19

inc a 1
dec b 2 3
dec a 2 2
halt
