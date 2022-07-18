using System;
using System.Collections.Generic;
using System.Globalization;
using System.Text.RegularExpressions;

namespace Services.Parsing
{
    public class InteruptedParser : LogParserBase
    {
        private readonly static Regex interuptedRegexp = new Regex(@"^\[(.+)\] (?'actor'[a-zA-Z\s`]+?)'s (?'skill'[a-zA-Z\s]+?) spell (?'action'is interrupted.|fizzles!)$"
                         , RegexOptions.IgnoreCase | RegexOptions.Compiled
                         , TimeSpan.FromMilliseconds(200));

        public override bool CanParse(string input)
        {
            return interuptedRegexp.IsMatch(input);
        }

        public override PlayerAction Parse(string input)
        {
            var pa = new PlayerAction(ParseMatchTypes.InteruptedOrFizzled);

            var match = interuptedRegexp.Match(input);
            pa.Action = match.Groups["action"].Captures[0].Value; 
            pa.EventOccuredAt = ParseDate(match);
            pa.ActingActor = match.Groups["actor"].Captures[0].Value;
            pa.Skill = match.Groups["skill"].Captures[0].Value;
            return pa;

        }
    }
}
