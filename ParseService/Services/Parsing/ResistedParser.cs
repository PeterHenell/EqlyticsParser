
using System;
using System.Collections.Generic;
using System.Globalization;
using System.Text.RegularExpressions;

namespace Services.Parsing
{
    public class ResistedParser : LogParserBase
    {
        private readonly static Regex regex = new Regex(@"^\[(.+)\] (?'target'[a-zA-Z\,\s'`\(\)]+?) (resisted|resist) (?'actor'[a-zA-Z\,\s'`\(\)]+?'s|your) (?'skill'[a-zA-Z\s'`]+?)!$"
            , RegexOptions.IgnoreCase | RegexOptions.Compiled
            , TimeSpan.FromMilliseconds(200));

        public override bool CanParse(string input)
        {
            return regex.IsMatch(input);
        }

        public override PlayerAction Parse(string input)
        {
            var pa = new PlayerAction(ParseMatchTypes.Resisted);
            var match = regex.Match(input);

            pa.EventOccuredAt = ParseDate(match);
            pa.ActingActor = match.Groups["actor"].Captures[0].Value;
            if (pa.ActingActor.EndsWith("'s"))
                pa.ActingActor = pa.ActingActor.Substring(0, pa.ActingActor.Length - 2);
            pa.Action = "resisted";
            pa.TargetActor = match.Groups["target"].Captures[0].Value;
            pa.Skill = match.Groups["skill"].Captures[0].Value.Trim();
            
            return pa;
        }
    }
}