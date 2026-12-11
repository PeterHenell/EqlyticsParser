using ParseService.Model;
using Services.Parsing;
using System;
using System.Collections.Generic;
using System.Text;
using System.Text.RegularExpressions;

namespace Services.Parsing
{
    internal class RaidParser : LogParserBase
    {
        private readonly static Regex regexp = new Regex(@"^\[(?'occuredAt'[a-zA-z0-9:\s]+)\] (?'actor'([a-zA-Z\s'`]+?|You))( has| have|) (?'action'joined|left) the raid.$"
            , RegexOptions.IgnoreCase | RegexOptions.Compiled
            , TimeSpan.FromMilliseconds(200));
        private readonly static Regex regexp2 = new Regex(@"^\[(?'occuredAt'[a-zA-z0-9:\s]+)\] Your raid was disbanded.$"
            , RegexOptions.IgnoreCase | RegexOptions.Compiled
            , TimeSpan.FromMilliseconds(200));

        public override bool CanParse(string input)
        {
            return regexp.IsMatch(input) || regexp2.IsMatch(input);
        }

        public override PlayerAction Parse(string input)
        {
            if (regexp.IsMatch(input))
            {
                var match = regexp.Match(input);
                var pa = Match(match, ParseMatchTypes.RaidAction);
                return pa;
            } else
            {
                var match = regexp2.Match(input);
                var pa = Match(match, ParseMatchTypes.RaidAction);
                pa.Action = "left";
                pa.ActingActor = "You";
                pa.Extra = "(Your raid was disbanded)";
                return pa;
            }

        }
    }
}
