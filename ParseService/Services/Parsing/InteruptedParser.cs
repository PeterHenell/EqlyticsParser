using System;
using System.Collections.Generic;
using System.Globalization;
using System.Text.RegularExpressions;

namespace Services.Parsing
{
    public class InteruptedParser : LogParser
    {
        private readonly static Regex lootRegex = new Regex(@"^\[(.+)\] (?'actor'[a-zA-Z\s`]+?)'s (?'skill'[a-zA-Z\s]+?) spell is interrupted.$"
                         , RegexOptions.IgnoreCase | RegexOptions.Compiled
                         , TimeSpan.FromMilliseconds(200));
        public override bool CanParse(string input)
        {
            return lootRegex.IsMatch(input);
        }

        public override PlayerAction Parse(string input)
        {
            var pa = new PlayerAction(ParseMatchTypes.Interupted);

            var match = lootRegex.Match(input);
            pa.Action = "interupted";
            pa.EventOccuredAt = ParseDate(match);
            pa.ActingActor = match.Groups["actor"].Captures[0].Value;
            pa.Skill = match.Groups["skill"].Captures[0].Value;
            return pa;
        }
    }
}
