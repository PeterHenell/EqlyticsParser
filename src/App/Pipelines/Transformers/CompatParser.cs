using ParseService.Model;
using System;
using System.Collections.Concurrent;

namespace App.Pipelines.Transformers
{
    internal class CompatParser
    {
        /// <summary>
        /// Tracks the current combat state.
        /// A combat starts on a Hit and ends when no Hit occurs for 10 seconds (based on event timestamps).
        /// </summary>
        private class CombatState
        {
            public Guid CurrentCombatId { get; set; } = Guid.Empty;
            public DateTime LastHitTime { get; set; } = DateTime.MinValue;
            public bool IsInCombat => CurrentCombatId != Guid.Empty;

            /// <summary>
            /// The timeout in seconds after which a combat is considered ended if no Hit occurs.
            /// </summary>
            public const int CombatTimeoutSeconds = 10;

            public void StartNewCombat(DateTime hitTime)
            {
                CurrentCombatId = Guid.NewGuid();
                LastHitTime = hitTime;
            }

            public void UpdateHitTime(DateTime hitTime)
            {
                LastHitTime = hitTime;
            }

            public void EndCombat()
            {
                CurrentCombatId = Guid.Empty;
                LastHitTime = DateTime.MinValue;
            }

            public bool HasCombatTimedOut(DateTime currentEventTime)
            {
                if (!IsInCombat)
                    return false;

                var timeSinceLastHit = currentEventTime - LastHitTime;
                return timeSinceLastHit.TotalSeconds > CombatTimeoutSeconds;
            }
        }

        // Thread-safe combat state - since pipeline may process actions in parallel,
        // but actions should be processed in sequence for combat tracking
        private static readonly object _lock = new();
        private static readonly CombatState _combatState = new();

        /// <summary>
        /// Resets the combat state. Useful for testing or when starting a new parsing session.
        /// </summary>
        public static void Reset()
        {
            lock (_lock)
            {
                _combatState.EndCombat();
            }
        }

        public static Func<PlayerAction, PlayerAction> AssignCombatID = (pa) =>
        {
            lock (_lock)
            {
                var eventTime = pa.EventOccuredAt;
                var isHit = pa.ParseMatchType == ParseMatchTypes.Hit;

                // Check if the current combat has timed out
                if (_combatState.IsInCombat && _combatState.HasCombatTimedOut(eventTime))
                {
                    // Combat ended due to timeout
                    _combatState.EndCombat();
                }

                if (isHit)
                {
                    if (!_combatState.IsInCombat)
                    {
                        // Start a new combat on first Hit
                        _combatState.StartNewCombat(eventTime);
                    }
                    else
                    {
                        // Continue existing combat, update last hit time
                        _combatState.UpdateHitTime(eventTime);
                    }
                }

                // Assign the current combat ID (or Empty if not in combat)
                pa.CombatId = _combatState.CurrentCombatId;

                return pa;
            }
        };
    }
}