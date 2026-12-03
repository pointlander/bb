# Formal model of the Hunter Biden laptop news story.
#
# This file is a 2-register Minsky program. Register machines of this
# kind are Turing-complete. It is a model of a public audit, not a
# finding about any person.
#
# Question "closed": every downstream claim about the laptop follows
# from the recorded public milestones. The halt instruction is the
# only place the model answers closed.
#
# Register A counts milestones. Register B is the residual. The audit
# records each milestone, then spends A. When A is already 0 the same
# instruction repeats. Nothing in that loop transfers control to the
# instruction that spends B, so the halt instruction is present and
# unreachable from the blank start.
#
# Milestones below are published events. They are recorded, not proved
# to imply closed.
#
#   fbi_seizure_2019_12_09
#     The FBI took possession of a laptop from a Wilmington repair shop
#     under subpoena on 9 December 2019.
#   nypost_2020_10_14
#     The New York Post published its laptop story on 14 October 2020.
#   platform_limits_2020_10
#     Major platforms limited distribution of that story in October 2020.
#   intel_letter_2020_10_19
#     On 19 October 2020, 51 former intelligence officials wrote that the
#     story had the earmarks of a Russian information operation and that
#     they had no evidence.
#   partial_email_auth_2022_03
#     In March 2022, news organizations reported that experts had
#     cryptographically authenticated some of the emails, not that every
#     claim downstream of the drive was settled.

question closed
register a milestones
register b residual

milestone fbi_seizure_2019_12_09
milestone nypost_2020_10_14
milestone platform_limits_2020_10
milestone intel_letter_2020_10_19
milestone partial_email_auth_2022_03

inc b 1
inc a 2
inc a 3
inc a 4
inc a 5
inc a 6
dec a 6 6
dec b 8 7
halt
