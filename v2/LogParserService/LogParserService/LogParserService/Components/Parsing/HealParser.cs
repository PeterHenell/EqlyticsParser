using EqParseModels.Models;
using System;
using System.Collections.Generic;
using System.Globalization;
using System.Text.RegularExpressions;

namespace LogParserService.Components.Parsing
{
    public class HealParser : LogParserBase
    {
        private readonly static Regex healRegex = new Regex(@"^\[(?'occuredAt'[a-zA-z0-9:\s]+)\] (?'actor'[a-zA-Z\s`'\-:]+?) (?'healedOrHeal'has been healed|healed) (?'target'.*?) (?'hotOrNot'over time for|for) (?'amount'\d+)(\s\()?(?'unrealizedAmount'\d+)?(\))? hit points( by |)(?'skill'[a-zA-Z\:\s'\.]+)?\.(?'extra'\s\([a-zA-Z]+?\))?$"
          , RegexOptions.IgnoreCase | RegexOptions.Compiled
          , TimeSpan.FromMilliseconds(200));

        public override bool CanParse(string input)
        {
            return healRegex.IsMatch(input);
        }

        public override PlayerAction Parse(string input)
        {
            var match = healRegex.Match(input);

            var hotOrNot = match.Groups["hotOrNot"].Captures[0].Value == "over time for" || match.Groups["target"].Captures[0].Value == "over time" ? true : false;
            var pa = hotOrNot ? new PlayerAction(ParseMatchTypes.HealOverTime) : new PlayerAction(ParseMatchTypes.Heal);

            pa.EventOccuredAt = ParseDate(match);
            pa.ActingActor = match.Groups["actor"].Captures[0].Value;
            var healedOther = match.Groups["healedOrHeal"].Captures[0].Value == "healed" ? true : false;

            pa.TargetActor = match.Groups["target"].Captures[0].Value;
            if (pa.TargetActor == "over time")
            {
                pa.TargetActor = pa.ActingActor;
                pa.ActingActor = null;
            }
            pa.Amount = int.Parse(match.Groups["amount"].Captures[0].Value);

            if (match.Groups["unrealizedAmount"].Success)
                pa.UnrealizedAmount = int.Parse(match.Groups["unrealizedAmount"].Captures[0].Value.Trim());
            if (match.Groups["skill"].Success)
                pa.Skill = match.Groups["skill"].Captures[0].Value;
            if (match.Groups["extra"].Success)
                pa.Extra = match.Groups["extra"].Captures[0].Value.Trim();

            pa.Type = hotOrNot ? "Heal Over Time" : "Direct Heal";
            pa.Action = healedOther ? "healed" : "was healed";
            
            return pa;
        }
    }
}
