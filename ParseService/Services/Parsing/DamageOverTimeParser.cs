using System;
using System.Collections.Generic;
using System.Globalization;
using System.Text.RegularExpressions;

namespace Services.Parsing
{
    public class DamageOverTimeParser : LogParser
    {
        private readonly static Regex damageOverTimeRegex = new Regex(@"^\[(.+)\] (?'target'[a-zA-Z\s'\-:]+?) (has|have) taken (?'amount'\d+) (?'type'.+?) from (?'skill'.+?) by (?'actor'[a-zA-Z\s'\-:]+)\.(?'extra'\s\([a-zA-Z]+?\))?$"
                   , RegexOptions.IgnoreCase | RegexOptions.Compiled
                   , TimeSpan.FromMilliseconds(200));
        public override bool CanParse(string input)
        {
            return damageOverTimeRegex.IsMatch(input);
        }

        public override PlayerAction Parse(string input)
        {
            var pa = new PlayerAction(ParseMatchTypes.DamageOverTime);
            var match = damageOverTimeRegex.Match(input);

            pa.EventOccuredAt = ParseDate(match);
            pa.TargetActor = match.Groups["target"].Captures[0].Value;
            pa.Amount = int.Parse(match.Groups["amount"].Captures[0].Value);
            pa.Type = match.Groups["type"].Captures[0].Value;
            pa.Skill = match.Groups["skill"].Captures[0].Value;

            pa.ActingActor = match.Groups["actor"].Captures[0].Value;
            pa.Action = "Damage Over Time";

            return pa;
        }
    }
}

