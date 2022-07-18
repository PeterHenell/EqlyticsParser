using System;
using System.Collections.Generic;
using System.Globalization;
using System.Text.RegularExpressions;

namespace Services.Parsing
{
    public class MissParser : LogParserBase
    {
        private readonly static Regex missesRegex = new Regex(@"^\[(.+)\] (?'actor'[a-zA-Z\s`'\-:]+?) (tries to|try to) (?'action'[a-zA-Z]+?) (?'target'[a-zA-Z\-:'` ]+?), but (?'what'[a-zA-Z\s']+?)!(?'extra' \([a-zA-Z\s]+?\))?$"
          , RegexOptions.IgnoreCase | RegexOptions.Compiled
          , TimeSpan.FromMilliseconds(200));

        public override bool CanParse(string input)
        {
            return missesRegex.IsMatch(input);
        }

        public override PlayerAction Parse(string input)
        {
            var pa = new PlayerAction(ParseMatchTypes.Miss);
            var match = missesRegex.Match(input);

            pa.EventOccuredAt = ParseDate(match);
            pa.ActingActor = match.Groups["actor"].Captures[0].Value;
            pa.Action = match.Groups["action"].Captures[0].Value;
            pa.TargetActor = match.Groups["target"].Captures[0].Value;
            if (match.Groups["extra"].Success)
                pa.Extra = match.Groups["extra"].Captures[0].Value;
            pa.What = match.Groups["what"].Captures[0].Value;
            if(match.Groups["extra"].Success)
                pa.Extra  = match.Groups["extra"].Captures[0].Value;
            return pa;
        }
    }
}
