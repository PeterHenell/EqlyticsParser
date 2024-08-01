using EqParseModels.Models;
using LogParserService.Components.Consumers;
using LogParserService.Components.MiddleLayer;
using LogParserService.Components.Parsing;
using LogParserService.Components.Producers;
using LogParserService.Components.RaidServices;
using LogParserService.Components.Transformers;
using System.Collections;
using System.Threading.Tasks.Dataflow;

namespace LogParserService.Components
{
    public class LogParserPipeline
    {
        private string playerName;
        //private RoosterService roosterService;
        private FixActors actorFixer;
        //private AFKMeasure afkmeasurer;
        private MarkPlayerActions markPlayerActions;

        public LogParserPipeline(string playerName, RoosterService roosterService)
        {
            this.playerName = playerName;
            //this.roosterService = roosterService;
            this.actorFixer = new FixActors(playerName);
            //this.afkmeasurer = new AFKMeasure();
            this.markPlayerActions = new MarkPlayerActions(roosterService);
        }

        public PlayerAction ProcessLine(string line)
        {
            var ap = ActionParser.Parse(line);
            if (ap.ParseMatchType == ParseMatchTypes.ParseFailed)
                return ap;

            ap = actorFixer.FixActorAndTarget(ap);
            ap = markPlayerActions.MarkIsPlayer(ap);
            //ap = afkmeasurer.Update(ap);
            ap = SequenceIdAssigner.Assign(ap);
            ap = CompatParser.AssignCombatID(ap);
            return ap;
        }

        /// <summary>
        /// Parses an IEnumerable<string> containing log lines
        /// Only returns playeractions for successfully parsed lines
        /// </summary>
        /// <param name="lines"></param>
        /// <returns></returns>
        public List<PlayerAction> ProcessMany(List<string> lines)
        {
            var list = new List<PlayerAction>();
            Parallel.ForEach(lines, l =>
            {
                var pa = ProcessLine(l);
                if (pa != null && pa.ParseMatchType != ParseMatchTypes.ParseFailed)
                {
                    list.Add(pa);
                }
                else
                {
                    Console.WriteLine($"failed to parse {l}");
                }
            });
            return list;
        }
    }
}
