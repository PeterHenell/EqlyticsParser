
using System;
using System.Collections.Generic;
using System.Globalization;
using System.Text.RegularExpressions;

namespace Services.Parsing
{
    public class SlainParser : LogParser
    {
        private readonly static Regex lootRegex = new Regex(@"^\[(.+)\] (?'target'[a-zA-Z\s'`]+?) has been slain by (?'actor'[a-zA-Z']+?)!$"
                         , RegexOptions.IgnoreCase | RegexOptions.Compiled
                         , TimeSpan.FromMilliseconds(200));
        public override bool CanParse(string input)
        {
            return lootRegex.IsMatch(input);
        }

        public override PlayerAction Parse(string input)
        {
            var pa = new PlayerAction(ParseMatchTypes.Slain);

            var match = lootRegex.Match(input);
            pa.Action = "slain";
            pa.EventOccuredAt = ParseDate(match);
            pa.ActingActor = match.Groups["actor"].Captures[0].Value;
            pa.TargetActor = match.Groups["target"].Captures[0].Value;
            return pa;
        }
    }
}
