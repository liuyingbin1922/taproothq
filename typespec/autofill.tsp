import "@typespec/http";
import "@typespec/openapi";

using Http;
using TypeSpec.OpenAPI;

namespace Taproot;

// The caller's canonical form fields, all empty bar the account email when no source
// states a contact. Keys are the profile's own and the set grows with it.
/**
 * Projected from your CV header, with the account email as a fallback — what the
 * extension writes into application forms.
 */
@summary("Your contact details in canonical autofill fields.")
@useAuth(SessionOrKey)
@opExample(#{
  returnType: #{
    data: #{
      first_name: "Ilya",
      last_name: "Strelov",
      email: "you@example.com",
      phone: "+1…",
      linkedin: "https://linkedin.com/in/you",
      portfolio: "https://ilya.dev",
    },
  },
})
@tag("Autofill")
@route("/me/autofill-profile")
@get
op getAutofillProfile(): Data<unknown> | Problem;

// Fills the form in the caller's own browser through the browser-tool channel. Paid AI
// route (unmetered). Only the extension's own Bearer session is admitted; anything else
// is a 403. The report names what was filled, deferred and left unmapped.
/**
 * Runs the autofill agent over the browser-tool wire — your extension on one end, the
 * agent on the other, routed strictly within your own channel. Requires the extension to
 * be connected, and authenticates only as the extension itself — a session cookie or an
 * API key gets a 403, since this call writes into whatever form your browser has open,
 * not just reads it.
 */
@summary("Drive your own browser to fill an application form.")
@useAuth(SessionOrKey)
@extension("x-audience", "extension")
@opExample(#{
  returnType: #{
    data: #{
      filled: 11,
      skipped: 2,
    },
  },
})
@tag("Autofill")
@route("/me/autofill/run")
@post
op runAutofill(): Data<unknown> | Problem;

/** One field read from the application form in the browser. */
model AutofillSuggestField {
  /** Exact question label as shown on the page; the suggestion is addressed back to it. */
  label: string;
  /** Control tag: input, select, or textarea. */
  tag?: string;
  /** Input type (text, email, number, checkbox, radio, ...). */
  type?: string;
  /** Value already on the page, so the caller can avoid overwriting what the person typed. */
  value?: string;
  /** Whether the form marks the question required. */
  required?: boolean;
  /** True for a custom-widget combobox whose options are read once opened. */
  combo?: boolean;
  /** Options already visible on the page (native select or radio/checkbox group). */
  options?: string[];
  /** Browser frame index the field was read from. */
  frame?: int32;
  /** Form index within that frame (-1 when outside any form element). */
  form?: int32;
}

/** The form's fields to propose values for; nothing on the page is written. */
model AutofillSuggestRequest {
  /** Fields to map, capped at 120 per call. */
  fields: AutofillSuggestField[];
}

/** One proposed value, returned for the user to review before filling. */
model AutofillSuggestion {
  /** Exact label copied from the requested field. */
  label: string;
  /** Proposed answer: an option text for native selects/groups, plain text otherwise. */
  value: string;
  /** Frame the proposal belongs to. */
  frame: int32;
  /** Form within that frame the proposal belongs to. */
  form: int32;
  /** Where the value came from: "bank" (recalled by question topic) or "profile" (mapped from profile fields). */
  source: string;
}

// Preview-only counterpart to /me/autofill/run: no browser-tool socket or DOM write.
/**
 * Proposes form answers from your canonical profile fields and answer bank in one batch,
 * without touching the page. Suggestions are grounded in profile values (never model-invented)
 * or recalled from your own saved answers by question topic. Returns which label/frame/form each
 * value belongs to and its source, so the caller can show an editable preview before filling.
 */
@summary("Propose answers for form fields without writing to the page.")
@useAuth(SessionOrKey)
@extension("x-audience", "extension")
@opExample(#{
  parameters: #{
    body: #{
      fields: #[
        #{ label: "Expected salary", tag: "input", type: "text", required: true, frame: 0, form: 0 }
      ],
    },
  },
  returnType: #{
    data: #[
      #{ label: "Expected salary", value: "70000", frame: 0, form: 0, source: "profile" }
    ],
  },
})
@tag("Autofill")
@route("/me/autofill/suggest")
@post
op suggestAutofill(@body body: AutofillSuggestRequest): Data<AutofillSuggestion[]> | Problem;
