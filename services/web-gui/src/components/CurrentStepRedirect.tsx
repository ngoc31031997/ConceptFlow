import { Navigate, useParams } from "react-router-dom";
import { useProjectFlow } from "../context/ProjectFlowContext";
import { currentStepRoute } from "../utils/flow";

/**
 * Sends a link that has no screen of its own any more to the step the project
 * stands at (see currentStepRoute); home when the project cannot be read.
 * Renders nothing until the server has answered for the project.
 */
export function CurrentStepRedirect() {
  const { id = "" } = useParams<{ id?: string }>();
  const flow = useProjectFlow();
  if (id && (!flow.loaded || flow.projectId !== id)) return null;
  const known = flow.project !== null && flow.project.project_id === id;
  return <Navigate to={known ? currentStepRoute(flow.flowStep, id) : "/"} replace />;
}
