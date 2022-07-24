using System;
using System.Collections.Generic;
using System.Globalization;
using System.Text.RegularExpressions;
using System.Linq;

namespace Services.Parsing
{
    public class ActionParser
    {
        public string PlayerName { get; }

        public ActionParser(string playerName)
        {
            this.PlayerName = playerName;
        }

        private class Fluent
        {
            static Dictionary<int,LogParserBase> Parsers = new() 
                {         {1, new DamageParser() }
                        , {2, new HealParser() }
                        , {3, new DamageOverTimeParser() }
                        , {4, new DamageOverTimeNoActorParser() }
                        , {5, new DamageShieldParser() }
                        , {6, new MissParser() }
                        , {7, new LootParser() }
                        , {8, new SlainParser() }
                        , {9, new ResistedParser() }
                        , {10, new BeginCastingParser() }
                        , {11, new InteruptedParser() }
                        , {12, new AffectedBySpellParser() }
                        , {13, new ActivateDiscParser() }
                        , {14, new UnknownParser() }
                };
            string Input;
            PlayerAction PlayerAction;
            LogParserBase Parser;
            string PlayerName;

            private PlayerAction FixActorAndTarget(PlayerAction pa)
            {
                if (pa.ActingActor is not null)
                {
                    if (pa.ActingActor.ToUpper() == "YOU")
                        pa.ActingActor = PlayerName;
                    if (pa.ActingActor.ToLower() == "your")
                        pa.ActingActor = PlayerName;
                }
                
                if (pa.TargetActor is not null)
                {
                    if (pa.TargetActor.ToUpper() == "YOU")
                        pa.TargetActor = PlayerName;
                    if (pa.TargetActor.ToLower() == "himself" || pa.TargetActor.ToLower() == "herself" || pa.TargetActor.ToLower() == "itself")
                        pa.TargetActor = pa.ActingActor;
                }
                if (pa.Action == "frenzy" || pa.Action == "frenzies")
                {
                    pa.TargetActor = pa.TargetActor.Replace("on ", "");
                }
                if (pa.Extra is not null)
                    pa.Extra = pa.Extra.Trim();
                return pa;
            }

            public Fluent(string input, string PlayerName)
            {
                this.Input = input;
                this.PlayerName = PlayerName;
            }
            public Fluent FindParser()
            {
                //for (int i = 1; i < Parsers.Count + 1; i++)
                //{
                //    var parser = Parsers[i];
                //    if (parser.CanParse(Input))
                //    {
                //        Parser = Parsers[i];
                //    }
                //}
                Parser = Parsers.OrderBy(x => x.Key).Where(x => x.Value.CanParse(Input)).First().Value;
                return this;
            }

            public Fluent Parse()
            {
                PlayerAction = Parser.Parse(Input);
                return this;
            }
            public Fluent FixActorAndTarget()
            {
                PlayerAction = FixActorAndTarget(PlayerAction);
                return this;
            }
            public PlayerAction Complete()
            {
                return this.PlayerAction;
            }
        }

        public PlayerAction Parse(string input)
        {
            return new Fluent(input, PlayerName)
                .FindParser()
                .Parse()
                .FixActorAndTarget()
                .Complete();
        }
    }
}